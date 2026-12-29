# pgproxy

A PostgreSQL proxy and connection pooler written in Go, built from the wire protocol up.

Apps connect to pgproxy instead of Postgres. pgproxy reads every message in both directions, and (in later stages) lets thousands of clients share a small pool of real database connections, the way PgBouncer does.

> **Status:** work in progress. Parts 1–2 of 8 done. Currently a transparent, protocol-aware pass-through proxy with query timing and graceful shutdown. Pooling, metrics and benchmarks against PgBouncer are coming.

## Why

Every Postgres connection is a separate server process that uses several MB of memory, and Postgres allows only about 100 connections by default. Modern apps (many pods, workers, serverless functions) open far more connections than they actually use, and most of them sit idle.

A pooler sits in the middle and lends a real connection to a client only while it is doing work.

```
 WITHOUT A PROXY                          WITH PGPROXY

 app ─┐                                   app ─┐
 app ─┼──► 1,000 connections ──► Postgres  app ─┼──► pgproxy ──► 20 connections ──► Postgres
 app ─┘                                   app ─┘
```

## What works today

- **Transparent proxying.** psql and other clients work through it unchanged: login, queries, large results.
- **Start-up handling.** Answers SSL/GSSENC requests with `N`, rejects cancel requests and unknown protocol versions, and logs the user and database of every connection.
- **Protocol-aware relay.** Reads every message in both directions with a tested reader/writer, and logs the type of each message (`Q`, `T`, `C`, `Z`, ...) at debug level. Data rows are counted, not logged one by one.
- **Buffered I/O.** Reads and writes are batched with `bufio` and flushed when caught up. Parsing every message brought a 100,000-row query from 1,266 ms down to about 25 ms (direct Postgres: about 18 ms, informal single run).
- **Query timing.** Every query is logged with its SQL text, duration and whether it failed.
- **Structured logs.** `log/slog` key=value output, with a `conn_id` on every line about a connection. Set `LOG_LEVEL` to `debug`, `info` (default), `warn` or `error`.
- **Measured overhead.** About 25% lower TPS than direct Postgres with 10 clients and very short queries on one machine, or about 0.86 ms per 7-query transaction. See [BENCHMARKS.md](BENCHMARKS.md).
- **Clean connection handling.** When either side closes, both are closed and both goroutines finish. After 11,643 short connections in 30 seconds, the goroutine count returned to its idle value of 5.
- **Race-checked.** `go test -race ./...` passes, and a `-race` build reported no data races in 60 seconds of pgbench with 20 clients.
- **Graceful shutdown.** On Ctrl+C or SIGTERM it stops accepting, closes idle sessions, lets running queries finish, and force-closes anything left after 30 seconds.
- **Survives Postgres restarts.** If Postgres goes down, clients get an error and the proxy keeps running. A connection lost in the middle of a query is logged as an error. See the [failure drills](NOTES.md#failure-drills).

## Quick start

Requirements: Go 1.27.5+, Docker, `psql`.

```bash
# Postgres
docker run -d --name pg -e POSTGRES_PASSWORD=postgres -p 5432:5432 postgres:17

# the proxy (listens on 6432)
go run ./cmd/pgproxy

# connect through the proxy
export PGPASSWORD=postgres
psql -h localhost -p 6432 -U postgres -c 'select 1'
```

Run the tests:

```bash
go test ./...
```

## Layout

```
cmd/pgproxy/         entry point: logger setup, starts the proxy
internal/protocol/   message reader/writer, start-up packet parsing (+ tests)
internal/proxy/      listener, client sessions, query timing
docs/protocol.md     the Postgres wire protocol as the proxy sees it
```

## Docs

- [Benchmarks](BENCHMARKS.md): setup, results and where the overhead comes from

- [Postgres wire protocol: what the proxy sees](docs/protocol.md): message layout, start-up flow, simple query flow

## Roadmap

- [x] Bytes flow: accept, relay, clean close, no leaks
- [x] Understand the traffic: messages both ways, query timing, structured logs, graceful shutdown
- [ ] Prove it: overhead benchmarks, race and leak checks, failure drills
- [ ] Observe and protect: Prometheus metrics, client limits, timeouts, settings
- [ ] Connection pooling: session and transaction modes, a waiting line
- [ ] Correct under load: extended protocol, Postgres restarts, profiling
- [ ] Benchmark against PgBouncer at 10, 100 and 1,000 clients
- [ ] Extensions: SCRAM auth, read/write splitting, replica health, per-tenant limits

## Known limits (for now)

- No TLS between client and proxy. The proxy answers "no SSL."
- Cancel requests (Ctrl+C during a running query in psql) are not supported.
