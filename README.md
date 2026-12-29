# pgproxy

A PostgreSQL proxy written in Go, built from the wire protocol up with only the standard library.

pgproxy sits between applications and Postgres. It reads every protocol message in both directions, times each query, and shuts down without cutting off running queries. Connection pooling is the next major phase.

> **Status: `v0.1.0`.** A transparent, protocol-aware pass-through proxy. It does not pool connections yet and is not ready for production. See the [roadmap](#roadmap).

## The problem

Each Postgres connection is a separate server process that uses several MB of memory, and the default limit is 100 connections. Applications running as many pods, workers or serverless functions open far more connections than they use, and most of them sit idle.

The end goal is to let many clients share a small set of real connections, the way PgBouncer does:

```mermaid
flowchart TD
    A[App] --> P
    B[App] --> P
    C[App] --> P
    P[pgproxy] -->|today: one connection per client| D[(Postgres)]
    P -.->|planned: small shared pool| D
```

Pooling safely means knowing exactly where each query and transaction ends. That is why this version starts with the protocol.

## Features

- **Transparent.** `psql` and `pgbench` work through it unchanged, including password login and large results.
- **Protocol-aware.** Decodes message boundaries in both directions and checks lengths before allocating memory.
- **Query timing.** Logs the SQL text, duration and outcome of every simple query.
- **Batched I/O.** Groups small messages into fewer system calls, and flushes before it might wait.
- **Graceful shutdown.** Stops accepting, closes idle sessions, lets running queries finish, and force-closes anything left after 30 seconds.
- **Failure handling.** Keeps running when Postgres goes down, and serves new clients once it is back.
- **Structured logs.** `log/slog` output with a `conn_id` on every connection's lines.

## Quick start

Requirements: Go 1.27.5+, Docker and `psql`.

```bash
# start Postgres
docker run -d --name pg -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:17

# start the proxy on port 6432
go run ./cmd/pgproxy
```

In another terminal:

```bash
export PGPASSWORD=postgres
psql -h localhost -p 6432 -U postgres -c 'select 1'
```

The proxy logs the query:

```
level=INFO msg="query done" conn_id=1 query="select 1" duration_ms=0 failed=false
```

Set `LOG_LEVEL` to `debug`, `info` (default), `warn` or `error`. The `debug` level also logs message types. Query text appears in the logs at `info`, so use `warn` if your SQL contains sensitive data.

The addresses are currently fixed: the proxy listens on `:6432` and connects to `localhost:5432`.

## How it works

### Life of a connection

```mermaid
sequenceDiagram
    participant C as Client
    participant P as pgproxy
    participant S as Postgres
    C->>P: SSLRequest
    P-->>C: N (no encryption)
    C->>P: StartupMessage (user, database)
    P->>S: Connect, forward StartupMessage
    Note over C,S: Login messages pass through
    C->>P: Q (query text)
    Note over P: Start timer
    P->>S: Q
    S-->>P: T, D, C, Z (columns, rows, done, ready)
    Note over P: Stop timer at Z, log the query
    P-->>C: T, D, C, Z
```

The proxy connects to Postgres only after it receives a valid start-up message, so invalid clients never use up a database connection.

### Inside a session

```mermaid
flowchart TD
    C[Client connection] --> R1[Client relay]
    R1 --> S[Postgres connection]
    S --> R2[Server relay]
    R2 --> C
    R1 -->|query started| Q[Query state with mutex]
    R2 -->|query finished| Q
    W[Shutdown watcher] -->|is it idle?| Q
    W -->|close| C
```

Each session has one relay goroutine per direction. When either side closes, both connections are closed, which wakes the other relay so that nothing is left behind.

### Design decisions

| Decision | Reason |
|---|---|
| Flush only when the read buffer is empty | Batches large results without holding back data the client is waiting for |
| Answer `SSLRequest` with `N` | Keeps traffic readable; terminating TLS is out of scope |
| Put a mutex around query state | Both relays and the shutdown watcher use it, and a client may send queries without waiting |
| Use two shutdown signals | One stops new work, the other enforces the 30-second deadline |

The protocol itself is described in [docs/protocol.md](docs/protocol.md).

## Performance

`pgbench`, 10 clients, 60 seconds per run, average of two runs. The client, proxy and database shared one Apple M3 machine.

| | Direct | Through pgproxy | Difference |
|---|---|---|---|
| Transactions per second | 4,171 | 3,067 | 26.5% lower |
| Average latency | 2.40 ms | 3.26 ms | 0.86 ms higher |

This is a demanding case: each transaction is seven very short queries, so the extra network hop is a large share of the total. Longer queries should show a smaller percentage. The setup and analysis are in [BENCHMARKS.md](BENCHMARKS.md).

**Batching matters.** The first version that parsed every message took 1,266 ms to relay 100,000 rows. Buffering reads and writes brought that down to about 25 ms, compared with about 18 ms directly (informal single runs).

## Testing

```bash
go test -race ./...
```

Automated tests cover the `protocol` package, including truncated messages and invalid lengths. The proxy as a whole was checked by hand:

| Check | Result |
|---|---|
| `-race` build, 20 clients, 60 seconds | No data races reported |
| 11,643 connections opened and closed in 30 seconds | Goroutines returned to the idle count of 5 |
| Postgres stopped during a query | Client gets an error, proxy recovers without a restart |
| Proxy restarted under load | Running queries finish, a new run works |
| Client killed during a query | Proxy cleans up at once, nothing left in Postgres after the query's run time |

Details of the last three are in [NOTES.md](NOTES.md#failure-drills).

## Project layout

```
cmd/pgproxy/         entry point: logging, signals
internal/protocol/   message and start-up packet parsing
internal/proxy/      listener, sessions, query timing, shutdown
docs/protocol.md     the wire protocol as the proxy sees it
BENCHMARKS.md        measurements and setup
NOTES.md             failure drills
```

## Roadmap

pgproxy is built in phases. Each phase is split into small stages, which the commit messages refer to.

- [x] **Phase 1: Relay.** Accept clients, forward traffic, clean up connections
- [x] **Phase 2: Protocol.** Message parsing, query timing, graceful shutdown
- [x] **Phase 3: Validation.** Overhead, race and leak checks, failure drills
- [ ] **Phase 4: Observability and limits.** Prometheus metrics, client limits, timeouts, configuration
- [ ] **Phase 5: Pooling.** Session and transaction modes, with a wait queue
- [ ] **Phase 6: Correctness under load.** Extended protocol, reconnecting, profiling
- [ ] **Phase 7: Comparison.** Benchmarks against PgBouncer with up to 1,000 clients
- [ ] **Phase 8: Extensions.** SCRAM authentication, read/write splitting, per-tenant limits

## Known limitations

- **No pooling yet.** Each client uses one Postgres connection.
- **No TLS.** Traffic is unencrypted, so clients that require SSL cannot connect.
- **No cancel requests.** Pressing Ctrl+C in `psql` does not stop a running query.
- **Extended protocol is forwarded but not timed.** Prepared statements work, but they do not appear in the query log.
- **Shutdown waits for queries, not transactions.** An open transaction is rolled back when its session closes.
