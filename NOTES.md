# Notes

## Failure drills

Run on 2026-12-29 with Postgres 17 in Docker and the proxy on the same machine.

### (a) Postgres stops during a query

**Did:** ran `select pg_sleep(30)` through the proxy, then `docker stop pg`.

- psql got `FATAL: terminating connection due to administrator command`, then `server closed the connection unexpectedly`.
- The proxy closed that session and kept running.
- After `docker start pg`, `select 1` worked without restarting the proxy.
- **Gap found and fixed:** the log did not say that Postgres had gone away. The proxy now logs `postgres connection dropped during a live query` at error level when Postgres closes the connection while a query is running.

### (b) The proxy restarts during load

**Did:** pressed Ctrl+C on the proxy while pgbench ran with 10 clients, then started the proxy again.

- Running queries finished, all sessions closed within a few milliseconds, and the proxy exited with no warnings or errors.
- All 10 pgbench clients aborted with `perhaps the backend died while processing`. pgbench does not reconnect.
- Postgres logged `unexpected EOF on client connection with an open transaction` for 8 of the 10 sessions. Shutdown waits for the running query, not for the whole transaction.
- After the restart, a 10-second run finished 32,043 transactions with no failures.

### (c) The client dies during a query

**Did:** ran `select pg_sleep(40)` through the proxy, then `pkill -9 psql`.

- The proxy closed both connections and went back to its idle goroutine count, long before the query would have ended.
- Postgres kept running the query: `pg_stat_activity` still showed it as `active` after the kill.
- Once the query's own run time had passed, the connection was gone from `pg_stat_activity`.
- Postgres usually notices a missing client only when it tries to send the result. The `client_connection_check_interval` setting can make it check earlier.
