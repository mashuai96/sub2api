# Bounded network cancellation

Upstream: github.com/lib/pq v1.10.9. Original license and source retained.

This local patch preserves the pq public package, COPY protocol, value encoders,
SQLSTATE error types, and successful prepared-statement cancellation behavior.

- Default connection initialization timeout is five seconds; explicit DSN and
  PGCONNECT_TIMEOUT retain precedence. Parent cancellation also covers SSL and
  authentication, including database/sql's DriverContext path.
- BEGIN starts its cancellation watcher before network I/O.
- Cancellation notifies PostgreSQL with an independent two-second budget. If
  notification or the original response stalls, close the underlying socket.
- Finish joins cancellation and timeout callbacks before reusing a connection.
- COPY ExecContext honors its own cancellation, not only the transaction's.
- Connection Close bounds its termination write and closes TCP directly.

No blanket short SQL timeout is added to long-running reports or maintenance.
Existing caller deadlines remain authoritative. Failed or ambiguous writes are
not converted into retry-safe successes; application idempotency remains intact.
