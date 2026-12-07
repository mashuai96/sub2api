# Async Video Integration

Current local follow-up: ms.5 manages video rules in channel pricing and exposes
them in model plaza. See [VIDEO_CHANNEL_PRICING_20261110.md](VIDEO_CHANNEL_PRICING_20261110.md)
for current configuration, precedence, compatibility and verification. The ms.3
description below records the original integration stage.

Status: locally deployed candidate `2.20.1-riyue-ms.3-video-local`, based on
`2.20.1-riyue-ms.2`. Three upgrade batches and synthetic WSL/Docker acceptance
completed on2026-11-09. No production deployment/database migration/account
change, real upstream inference or GitHub push is included. The exact current
evidence and remaining gates are in [VIDEO_UPGRADE_ACCEPTANCE.md](VIDEO_UPGRADE_ACCEPTANCE.md).

## Source and Compatibility

Ported from the supplied `sub2api-0.2.18-q5(1)` video fork. The reviewed source
documents were `BUILD.md`, `audit/video-review/REPAIR.md`, the async-video design,
the group/account settings guide, and `src/docs/seedance-api.md`. The repair
report describes the implemented protocol more precisely than the older design.
This is an adaptation to the newer target, not a replacement of its gateway.

- Native Grok, Seedance and MiniMax H3 routes retain their existing behavior.
- The usage lists still select persisted `first_token_ms` and `duration_ms`.
  The 876ms/8.18s regression, v2.19.4 modal and existing colors remain unchanged.
- The API-key Fast billing policy and newer authentication/accounting remain.
- Existing video model prices remain USD/second. They are never reinterpreted
  as USD/request when enabling async per-request billing.
- No donor environment, credentials, database, built binary or dependencies
  were copied into deployment configuration.

## Operator Configuration

1. Configure the existing image/object-storage settings with a tested storage
   backend. Async video reuses this storage service under the `video/` prefix.
   Missing storage rejects submission before any upstream request.
2. In account create/edit, configure **Async video upstream** on an API-key
   account: protocol, existing Base URL and key, optional JSON mapping, and
   video inflight cap. A cap of 0 is unlimited. Existing proxy and header
   overrides are reused for submission and polling.
3. Bind the account to an explicit platform group, not a composite group.
   Account model mapping still selects the upstream model. API-key text-only
   model mapping is not extended to video by this integration.
4. In group settings, select async per-second/per-request pricing, configure
   resolution prices and optional ordered rules, and set the user inflight cap.
   The default cap is 5; 0 is unlimited. Admission uses this group's configured
   limit against the user's total pending video tasks, including other groups.
5. Use an API key bound to that group to submit and query tasks. A different
   user or key cannot read, download or retry the task.

The new UI intentionally targets API-key accounts. The service also recognizes
eligible Grok credentials; this port does not add a Grok OAuth setup workflow.

### Adapters

| Protocol | Upstream contract |
| --- | --- |
| `grok_video` | Grok async video submission/status |
| `seedance_ark` | Ark content-generation tasks |
| `openai_video` | JSON aggregation API using `/v1/videos`, status and content |
| `json_video` | Declarative JSON submit/status field mapping |
| `wan_video` | DashScope `wan2.7-t2v`, text only,720P/1080P,2-15seconds |
| `minimax_video` | `MiniMax-Hailuo-2.3`,1080P/6seconds,text or first frame |

`grok_video` requires a Grok account/group, not an OpenAI account. Per-model
capability profiles can restrict supported fields/dimensions, not extend the
adapter. Explicit configuration templates and upstream contract references are
in [VIDEO_PROVIDER_TEMPLATES.md](VIDEO_PROVIDER_TEMPLATES.md).

`openai_video` is **not** an implementation of OpenAI's official multipart
upstream video API. Accepting multipart input locally does not change this:
the adapter submits JSON, with uploaded reference images encoded as data URLs.
Special signatures, non-JSON workflows and unsupported reference types need a
separate adapter. The selected upstream must actually support the configured
model, resolution, quality and duration; the adapter does not add model support.

Example `credentials.video_protocol_config` for `json_video`:

```json
{
  "submit_path": "/jobs",
  "query_path": "/jobs/{id}",
  "task_id_path": "data.id",
  "status_path": "data.status",
  "url_path": "data.video.url",
  "duration_path": "data.duration",
  "resolution_path": "data.resolution",
  "progress_path": "data.progress",
  "error_path": "error.message",
  "statuses": {"pending": "processing", "done": "succeeded", "error": "failed"},
  "min_duration": 1,
  "max_duration": 15,
  "default_duration": 8
}
```

Optional `fields` maps normalized request keys to JSON paths. If present, every
supplied normalized field must have a mapping. `extra_fields` explicitly allows
additional request fields; it is not an unrestricted pass-through.

### Pricing Rules

Rules are ordered; the first matching model, quality, resolution, duration,
input mode, reference-video presence and audio choice wins. Blank match fields
mean any value; `model: "*"` matches any model. An unset/zero maximum duration
means no upper bound. Explicit zero price is valid; a blank price is not free.

```json
[
  {"model":"example-video","quality":"high","resolution":"1080p","min_duration":1,"max_duration":10,"mode":"per_second","unit_price":0.2},
  {"model":"*","mode":"per_request","unit_price":1.5}
]
```

All prices above are illustrative USD amounts, not provider quotations.
Without a matching rule, unified tasks require an explicit price for the
configured mode and resolution/model. Missing per-request prices no longer
fall back to per-second/default prices in this workflow. Native media fallback
behavior is unchanged. Configure explicit prices before accepting requests.

The effective group/user multiplier is frozen at acceptance, or replaced by the
video-independent multiplier when enabled. Rules, fallback prices and account
cost multiplier are also frozen. Later edits do not reprice accepted tasks.

## Public API

All endpoints require normal API-key authentication and task ownership.
Equivalent root aliases omit `/v1`.

| Method | Path | Result |
| --- | --- | --- |
| POST | `/v1/videos/tasks` | 202, durable `vidtask_...` identifier |
| GET | `/v1/videos/tasks` | Recent tasks owned by this user/key |
| GET | `/v1/videos/tasks/{id}` | Read-only status; no processing side effects |
| GET | `/v1/videos/tasks/{id}/content` | 302 to own storage after settlement |
| POST | `/v1/videos/tasks/{id}/retry-storage` | Retry transfer, never regenerate |
| POST | `/v1/videos/tasks/{id}/cancel` | 409: upstream cancellation unsupported |

`POST /v1/videos` and `/v1/videos/generations` use the unified flow for platforms
without an existing native video handler. Existing Grok/MiniMax/composite
dispatch remains in place. Use `/v1/videos/tasks` explicitly for this workflow.

```json
{
  "model": "example-video",
  "prompt": "A slowly moving camera over a mountain lake",
  "seconds": 8,
  "resolution": "720p",
  "aspect_ratio": "16:9"
}
```

JSON and multipart input support `input_reference`; each uploaded reference
image is limited to 20 MiB, also subject to the gateway's request-body limit.
Explicit invalid/fractional/nonpositive duration or object-style file reference
is rejected rather than silently replaced. Protocol-specific unsupported quality
or extra fields return 400 before upstream submission.

Use `Idempotency-Key` for submission retries. The same key and normalized payload
returns the existing task; a different payload returns 409. Never use a new key
to retry a submission whose upstream outcome is unknown.

Public states are `queued`, `in_progress`, `completed`, `failed` and `canceled`.
Recoverable storage/settlement work remains nonterminal; stage/review metadata
distinguishes it from generation failure. Errors expose stable local codes,
not upstream URLs, credentials or raw provider errors. Storage retry schedules
the existing task and never regenerates the video.

## Persistence and Billing

- Migrations `338_video_tasks.sql`, `339_video_task_recovery.sql`,
  `340_video_usage_quality.sql` and `341_video_work_queues.sql` add task persistence,
  group settings, quality, work phases/backoff and operation audit history.
  Historical migrations and usage rows are not rewritten.
- SQL transaction locks serialize user/account admission across processes.
  Submission reserves balance or checks pending subscription/key reservations.
  The estimate covers the maximum configured supported price/duration, not
  necessarily the final request cost. Unused balance hold is released at billing.
- Polling, storage transfer and settlement have independent pools of4/2/2 workers
  per process and durable leases. Backoff grows from10 to300seconds;8 consecutive
  storage/settlement failures require review. Reader roles do not start workers.
- Successful transfer, usage insertion, hold release, charge and task completion
  share the durable billing transaction. Repeated settlement is idempotent.
  Video settlement does not use the newer text-usage asynchronous outbox.
- Actual completed duration is retained; it is not truncated to 15 seconds.
  Usage includes video quantity, seconds, resolution, quality, billing mode and
  an authorized own-storage download link. An actual charge beyond the accepted
  reservation goes to review before downloading or debiting.
- Simple mode records usage without balance/account charges. Optional simple
  mode API-key rolling windows continue to accumulate according to policy.
- Generation failure and expiry refund owned holds once. A transfer failure
  keeps its hold and upstream result internally for retry; it is not free output.
- Unknown submit outcome is not automatically resubmitted or immediately
  refunded. A 2xx response missing its task ID is also treated as uncertain.
  Admin operations can attach the exact verified provider task ID or resolve
  without charging the user; unknown/review tasks retain their hold.
- Task expiry is 24 hours. A saved pending settlement is not expired/refunded;
  accounting must recover first. Output retention is 72 hours, cleaned every
  10 minutes. Usage history remains; only expired video objects are removed.

## Safety and Limits

- Downloads use the existing SSRF-aware client, bounded to200MiB per video
  and2 simultaneous transfers per process. Transfers stream through temporary
  files with32KiB buffers; Linux unlinks open files for crash cleanup. S3 uploads
  read streams, while a legacy custom-storage fallback is capped at8MiB.
  Cross-origin redirects strip supplied authentication/custom headers, including
  redirects to subdomains.
- Transfer uses the global/environment-proxy download client, not necessarily
  the account's proxy. Account proxies apply to submit/status requests.
- Active tasks guard account credential/proxy edits and deletion; admission
  verifies the connection fingerprint under an account lock, not `updated_at`.
  Storage setting edits are blocked while tasks/retained objects depend on them.
  Backup S3 edits are also conservatively blocked even for separate storage.
  These guards do not protect manual environment/config-file changes: drain
  before such changes. This port does not snapshot secrets or storage instances.
- Storage retry for authenticated `/content` endpoints needs a working account
  and refreshed metadata. A deleted account is not universally recoverable.
- Existing platform quota admission/settlement still applies, but video holds
  are not a new platform-specific reservation system across all media types.
- Built-in adapters cannot confirm upstream cancellation. Returning 409 avoids
  falsely refunding a task that the provider is still executing and charging.
- Do not roll back to a binary without this task worker while work/holds remain.
  Drain or reconcile tasks first, retain the database and storage, and validate
  mixed-version operation before any future deployment.

## Reproducible Verification

The initial integration checks below were performed before the three subsequent
upgrade batches. Current final results, image identity and cleanup are recorded
separately in [VIDEO_UPGRADE_ACCEPTANCE.md](VIDEO_UPGRADE_ACCEPTANCE.md).

Initial local checks on2026-11-09:

- Frontend: 163 focused tests plus 3 locale tests; typecheck and production build.
- Browser: 6 account/group settings scenarios at 1440/390/320px and 8 user/admin
  usage scenarios at 1440/768/390/320px, including form round-trip and 876ms timing.
- Backend: 775 focused passing test/subtest events, plus 97 repository unit
  events. An additional actual RecordUsage regression verifies frozen pricing,
  stable settlement identity and the single atomic usage-write path. Race checks
  passed 134 test/subtest events across the video/SubMS suite and this added case.
  Counts are events, not unique top-level test functions across all runs.
- Disposable PostgreSQL: migrations applied twice, group persistence/clearing,
  concurrent billing dedup, holds/refunds, stale-submit rejection and download
  ownership. This used a memory-backed container with no external network.
- Linux amd64 embedded binary compiled and its version command executed in an
  isolated container. It is a local candidate, not a published release.
- Expanded group regression produced 1,444 passes and one intermittent
  `TestPelicanGroupRouterRoutesThroughTheOpenAIScheduler` failure. The unchanged
  baseline `e514b2295` reproduced this failure in 2 of 3 expanded runs, while
  10 standalone runs passed. It is retained as a known baseline test issue,
  not hidden by changing scheduling behavior. No full-suite pass is claimed.

From `backend`:

```bash
go test -count=1 ./internal/service ./internal/handler ./internal/server/middleware ./internal/repository ./internal/server/routes ./internal/handler/admin \
  -run 'Video|Seedance|Grok|MiniMaxH3|SubMS|ServiceTier|UsageBilling|OpenAIGatewayServiceRecordUsage|UsageLog'
go test -tags unit -count=1 ./internal/repository -run 'Video|UsageBilling|UsageLog'
go test -race -count=1 ./internal/service ./internal/handler ./internal/server/middleware -run 'Video|SubMS'
go test -tags video_integration -count=1 ./internal/repository -run '^TestVideoPortPostgres$'
go build -tags embed -o ../.build/sub2api-video ./cmd/server
```

The PostgreSQL test requires `VIDEO_TEST_POSTGRES_DSN`, refuses any database name
except `sub_ms_video_test`, and is intended only for a disposable, empty database
with synthetic data. It applies all migrations; never point it at production.

Frontend commands and isolated browser setup follow `SUB_MS_BUILD.md`. Include
`videoSettings.spec.ts`, `VideoPriceRulesField.spec.ts`, the usage suites, and run
both `scripts/verify-usage-ui.cjs` and `scripts/verify-video-ui.cjs` after building.
Browser API responses are synthetic; no provider inference is performed.

Validation does not include paid-provider generation, real object-store access
or production load. Those checks remain necessary before enabling real billing.
