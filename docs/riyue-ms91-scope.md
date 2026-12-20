# MS.91: official v2.30.3 plus selected cache/usage features

The source baseline is ranxi2001/sub2api tag v2.30.3, peeled commit
26749ffeac7c5e2b67e7c8f8481dc6e5a36653ca. This is a fresh checkout in sub_ms_3.
It does not inherit the complete MS.90/Riyue source overlay.

## Selected behavior

- Account cache-read billing policy: explicit enable, cap/multiplier/subtraction,
  deterministic per-request sample, and up to 100 exempt users.
- OpenAI small-input account selection: configurable threshold, enabled only by
  the account switch; uncertain/media/opaque inputs are not treated as zero.
  Dispatch and strict session protections remain authoritative.
- Customer response usage, usage history and billing share the frozen cache
  classification. Reduced cache becomes ordinary input. Total input and output
  remain unchanged; OpenAI and Anthropic bucket conventions stay distinct.
  Gemini native usageMetadata and Gemini/Antigravity compatibility adapters
  use the same projection; Gemini prompt totals and thoughts/output split stay
  intact while cached classification and reported modality subtotals change.
- Procurement statistics and account quota retain original upstream usage,
  original account prices and original multipliers. Multi-step/compaction and
  Free Fast/UltraFast use their original upstream pricing basis.
- Admin token details include original/billed audit. Customer DTOs do not expose
  procurement or original cache audit. Both usage pages have two-line latency
  and separate TPS/cache columns, with the official queue/timing semantics.

## Shared-database compatibility

Compatibility is separated from product features. Exact historical migration
name/checksum pairs are recognized without replaying, rewriting or deleting
history. The existing rolling-peer destructive-cleanup deferrals are retained.
Cache metadata migrations preserve durable-event audit when another version
writes a usage row. Earlier video data remains intact; official video SQL binds
to the already published video_task_history table, avoiding the legacy custom
video_tasks table. Existing reservation constraints and transfer fields are
validated before reuse. These are database-binding adaptations, not a revival
of old custom video or other custom features.

## Release scope

Only 9009 is replaced. 9010, ACX, proxy/WAF routes, production account settings
and prices are preserved. Validation uses isolated fixtures and invalid-auth
health checks, without paid inference or customer request replay.
The complete exact deployed source is published to mashuai96/sub2api main via
a fast-forward commit. Deployment, source publication, rollback material and
cleanup evidence are recorded under ops/reports/subms3-cache-9009 in the operator
workspace.
