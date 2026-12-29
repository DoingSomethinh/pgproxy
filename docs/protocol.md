# Postgres Wire Protocol: What the Proxy Sees

How psql and Postgres talk over TCP, and what passes through the proxy.

**Sources (official docs, the source of truth):**
- [Frontend/Backend Protocol: Message Flow](https://www.postgresql.org/docs/current/protocol-flow.html)
- [Frontend/Backend Protocol: Message Formats](https://www.postgresql.org/docs/current/protocol-message-formats.html)
- [Frontend/Backend Protocol: Overview](https://www.postgresql.org/docs/current/protocol-overview.html)

Terms: **frontend** = the client (psql, an app). **Backend** = the Postgres server.

---

## 1. Message layout

### Normal message (everything after start-up)

```
┌──────┬───────────────────┬──────────────────┐
│ type │      length       │       body       │
│ 1 B  │  4 B, int32       │  length - 4 B    │
└──────┴───────────────────┴──────────────────┘
          └── length counts itself + body ─────┘
              (NOT the type byte)
```

- **Type:** 1 byte, an ASCII letter (`Q` = 81, `Z` = 90).
- **Length:** 4 bytes, **big-endian** (most important byte first, the "network byte order").
- **Body:** `length - 4` bytes.

**Example: `select 1` (14 bytes total)**
```
51 │ 00 00 00 0D │ 73 65 6C 65 63 74 20 31 00
Q  │     13      │  s  e  l  e  c  t     1 \0
```

### Start-up message (the first message only): no type byte

```
┌───────────────────┬───────────────────┬─────────────────────────────────┐
│      length       │       code        │  key\0 value\0 key\0 value\0 \0 │
│  4 B, int32       │  4 B, int32       │                                 │
└───────────────────┴───────────────────┴─────────────────────────────────┘
```

The **code** says what kind of first message it is:
- **StartupMessage:** protocol version 3.0, followed by parameters (`user`, `database`, ...)
- **SSLRequest:** "can we use SSL?"
- **CancelRequest:** cancel a running query

**Why no type byte:** type letters belong to protocol version 3, but the version number lives *inside* this message. So the first message needs one fixed layout that every Postgres version can read.

---

## 2. Start-up flow

From psql's first byte until it may send a query.

```mermaid
sequenceDiagram
    participant C as psql (frontend)
    participant S as Postgres (backend)
    C->>S: SSLRequest (no type byte)
    S-->>C: 'N' (single byte: no SSL)
    C->>S: StartupMessage (no type byte): user, database, version 3.0
    S-->>C: R AuthenticationSASL (prove your password)
    C->>S: p SASLInitialResponse
    S-->>C: R AuthenticationSASLContinue
    C->>S: p SASLResponse
    S-->>C: R AuthenticationSASLFinal
    S-->>C: R AuthenticationOk
    S-->>C: S ParameterStatus (many: server_version, client_encoding, ...)
    S-->>C: K BackendKeyData (process ID + secret key)
    S-->>C: Z ReadyForQuery (status I)
```

In words:
1. psql asks about SSL. Docker Postgres answers `N` (no), so psql continues without encryption.
2. psql sends the **StartupMessage**: user, database, protocol version.
3. Postgres checks its config, then asks for a password (SCRAM: several `R` / `p` rounds).
4. **AuthenticationOk** (`R`, code 0): the login worked.
5. **ParameterStatus** (`S`, many): server settings like `server_version`.
6. **BackendKeyData** (`K`): an ID for this session (used for cancel requests).
7. **ReadyForQuery** (`Z`): psql may now send queries.

### What the proxy does at start-up

```mermaid
sequenceDiagram
    participant C as psql
    participant P as proxy
    participant S as Postgres
    C->>P: SSLRequest
    P-->>C: 'N' (answered by the proxy, Postgres never sees it)
    C->>P: StartupMessage (user, database, version 3.0)
    Note over P: log user + database
    P->>S: dial, then forward the exact StartupMessage bytes
    Note over C,S: from here on, messages are relayed both ways
```

| First packet | Proxy action |
|---|---|
| SSLRequest / GSSENCRequest | Reply `N`, read the next packet (at most 3 times) |
| CancelRequest | Log "not supported", close |
| StartupMessage v3.0 | Log user + database, dial Postgres, forward the packet |
| Anything else | Log the unknown code, close |

The proxy answers `N` so the traffic stays unencrypted and readable. With SSL end-to-end, it couldn't see any messages.

---

## 3. Simple query flow

### Success: `select 1`

```mermaid
sequenceDiagram
    participant C as psql
    participant S as Postgres
    C->>S: Q Query "select 1"
    S-->>C: T RowDescription (column name "?column?", type int)
    S-->>C: D DataRow "1" (one D per row)
    S-->>C: C CommandComplete "SELECT 1"
    S-->>C: Z ReadyForQuery (status I)
```

- **T**: column info, sent once before the rows
- **D**: one message **per row**
- **C**: the rows are done. Its text (`SELECT 1`) is where psql gets `(1 row)`.
- **Z**: the query is over, so the next one can be sent

psql draws the table (`?column?`, `----`, `(1 row)`) itself. Postgres sends only structured data.

### Failure: `select 1/0`

```mermaid
sequenceDiagram
    participant C as psql
    participant S as Postgres
    C->>S: Q Query "select 1/0"
    S-->>C: E ErrorResponse "division by zero"
    S-->>C: Z ReadyForQuery (status I)
```

**Every query, success or failure, ends with exactly one `Z`.** A failed query doesn't kill the connection.

---

## 4. ReadyForQuery status byte

The body of `Z` is one byte:

| Byte | Meaning |
|---|---|
| `I` | Idle: not in a transaction |
| `T` | Inside a transaction block (after `BEGIN`) |
| `E` | Inside a **failed** transaction block (only `ROLLBACK` works now) |

Transaction pooling (planned) will use this byte to know when it's safe to take a connection back (`I`).

---

## 5. Same letter, different message

A type letter only has meaning **together with its direction**.

| Letter | Client → Server | Server → Client |
|---|---|---|
| `D` | Describe | DataRow |
| `E` | Execute | ErrorResponse |
| `C` | Close | CommandComplete |
| `S` | Sync | ParameterStatus |

So the proxy must always know which direction it is reading.

---

## 6. Message cheat sheet

| Letter | Name | Sent by | Meaning |
|---|---|---|---|
| (none) | StartupMessage / SSLRequest / CancelRequest | Client | First message |
| `Q` | Query | Client | Run this SQL text |
| `p` | Password / SASL response | Client | Password exchange |
| `X` | Terminate | Client | "I'm leaving" |
| `R` | Authentication* | Server | Login steps; code 0 = OK |
| `S` | ParameterStatus | Server | A server setting |
| `K` | BackendKeyData | Server | Session ID for cancel |
| `Z` | ReadyForQuery | Server | Ready, plus status `I` / `T` / `E` |
| `T` | RowDescription | Server | Column names and types |
| `D` | DataRow | Server | One row |
| `C` | CommandComplete | Server | Statement done |
| `E` | ErrorResponse | Server | Something failed |

Full list: [Message Formats](https://www.postgresql.org/docs/current/protocol-message-formats.html).
