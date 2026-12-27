# Benchmarks

## Pass-through proxy overhead (Stage 13, 2026-12-27)

### Setup

| Thing | Value |
|---|---|
| Machine | Apple M3, 8 cores, 16 GB RAM, macOS 27.0 |
| Go | 1.27.5 |
| Postgres | 17.12, in Docker 29.10.2 (8 CPUs, 8.3 GB RAM) |
| pgbench | 15.20, scale 10, simple query mode, built-in TPC-B-like test |
| Load | 10 clients, 2 threads, 60 seconds per run |
| Proxy logs | `LOG_LEVEL=warn` |

pgbench, the proxy and Postgres all ran on the same machine. The runs took turns: direct, proxy, direct, proxy.

```bash
pgbench -i -s 10 -h localhost -p 5432 -U postgres postgres
LOG_LEVEL=warn go run ./cmd/pgproxy
pgbench -c 10 -j 2 -T 60 -h localhost -p 5432 -U postgres postgres   # direct
pgbench -c 10 -j 2 -T 60 -h localhost -p 6432 -U postgres postgres   # proxy
```

### Results

| Run | TPS | Average latency | Failed |
|---|---|---|---|
| Direct 1 | 4,319 | 2.315 ms | 0 |
| Proxy 1 | 3,129 | 3.196 ms | 0 |
| Direct 2 | 4,023 | 2.486 ms | 0 |
| Proxy 2 | 3,005 | 3.328 ms | 0 |

| Average | Direct | Proxy | Overhead |
|---|---|---|---|
| TPS | 4,171 | 3,067 | 26.5% lower |
| Latency | 2.40 ms | 3.26 ms | 0.86 ms (36%) higher |

Runs of the same kind differed by 4-7%, so read this as "about 25%", not an exact figure.

### Where the overhead comes from

Each transaction is 7 queries sent one at a time, so the proxy adds about 0.12 ms per query. This is reasoning, not yet confirmed with a profiler:

- **Extra system calls.** For each small query the proxy does about 2 reads and 2 writes.
- **Extra wake-ups.** A goroutine sleeps until bytes arrive and must be woken, once for the query and once for the reply.
- **Shared CPU.** pgbench, the proxy and Postgres compete for the same 8 cores.

Checking message types and taking an uncontended lock should be tiny next to these.

The percentage depends on the workload. These queries are very short and Postgres is local, so a small fixed cost looks large. If the cost stayed at 0.86 ms, it would be under 2% of a 50 ms transaction.
