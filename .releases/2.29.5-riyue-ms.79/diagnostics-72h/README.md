# Sub MS request diagnostics retention

This systemd job runs on the database host, independently of the serving slot.
It applies a fixed 72-hour UTC cutoff to `public.request_connection_traces.started_at`
and `public.request_timing_details.created_at` only. Each run removes rows strictly
older than its cutoff. The timer runs at five-minute boundaries, retrying deferred
work on the next tick. No changes to user usage, billing, other logs or backups.

The existing local `subms-postgres-local` PostgreSQL container, the `sub2api`
database and a reviewed, non-login `riyue_detail_retention` role are required.
Use `/opt/sub2api-maintenance/diagnostics-72h` for the script, with a root-only
`identity.json` reviewed against the deployment. Generate its contents locally
on that host using the read-only query in `start()` (system identifier as a
string, database and relation OIDs as integers). Never commit runtime identity.
On a restored or rebuilt database, recheck the data location, time-column
indexes, grants, dependencies and backups before provisioning a new identity.

Install both units in `/etc/systemd/system`. Prepare `/var/lib/subms-diagnostics-72h`
as a root-owned directory with mode 0700, then run `python3 -I -B retention.py check`
for a plan-only validation. After verifying the plan and a current restore-tested
backup, start the service once, verify the cutoff and enable the timer. Inspect
`last.json` and the systemd journal for completion or deferrals. Disable the timer
and stop the service to suspend future batches. Committed removals can only be
recovered from backups. No table rewrite or exclusive maintenance window is required.
