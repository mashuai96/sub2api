# Sub MS.94 — official v2.32.3 source integration

## Scope and provenance

This document records the integrated and verified **MS.94 release deployed to the
idle 9009 slot on 2026-12-25**. The tested build revision is
`47badae484f529d2b49813282503f13355edbff3`; publication adds only this status update
and release provenance, without changing tested runtime inputs. GitHub publication
and cleanup have separate receipts and are not implied by application health.
MS.93 remains reserved for the separate stream-recovery candidate; that unpublished
candidate (`e71e0985`) is not an input to this release.

| Role | Verified source |
| --- | --- |
| Complete published MS.92 / ours | `22e8e0ea7ee2518413a65b6f7acd0f67aae1b763` |
| Official v2.32.1 / merge base input | `eff6ae3491a16ae238d6d700174d52a517e15239` |
| Official v2.32.3 / incoming input | `a2f36b52dff6d5e4438980a2de3eb75400e255e2` |
| Candidate VERSION | `2.32.3-riyue-ms.94` |

The independent source repository is
`F:\code\AI\sub9007\.release-work\subms3-ms94-20261225\source`.
It is shallow and has no usable merge base for an ordinary history merge. The
integration therefore uses explicit per-file three-way inputs, not an unrelated-
histories merge or a replacement with the upstream tree.

The official delta contains 237 paths: 186 modifications and 51 additions, with
no deletions, renames, or mode changes. Fourteen paths overlap published local
customizations. Thirteen merged textually; VERSION was the only textual conflict
and was resolved explicitly to MS.94. Approved compatibility overlays below are
separate from those mechanical merges. The original plan, each path's three blob
identities, overlap resolutions, final hashes and retention checks are recorded
outside the source in
`F:\code\AI\sub9007\ops\reports\subms3-ms94-20261225\merge.json`.

## Verified incoming changes

These items were verified against the actual v2.32.1-to-v2.32.3 source delta.
Availability of new code does not authorize enabling it on a mixed-version fleet.

- Independent API-key daily-usage reset; separate 5-hour/7-day limit updates;
  protection against writing stale quota fields; ownership-scoped live quota
  snapshots with authoritative rolling reset timestamps. Normal-mode DB-only
  daily admission and Beijing-calendar-day reset are deliberately **not active**
  in MS.94; the published cache-expiry/invalidation protocol remains in use.
- OpenAI WebSocket ingress `auto` mode, native-handshake fallback to the existing
  HTTP bridge when eligible, and local handshake cooldown. Previous response /
  owner-protected and strict routing restrictions remain in the fallback checks.
  Generic model/account/channel 404 errors are not evidence that the Responses
  endpoint is unsupported and do not justify protocol fallback.
- Optional shared email-code admission protection, revision-checked settings
  updates, queue admission changes and script-rejection transaction fallback.
  The new notification reservation ledger is retained as inactive source, not
  used by MS.94's production notification-send path.
- Optional recharge-based login CAPTCHA exemption, optional recharge fee-waiver
  thresholds, CNY recharge/funds reporting, Qufu/Wanfubao payment-provider support,
  and BEpusdt dual-C2C rate-source support.
- Optional strict quality patrol with correct-answer/reasoning-token thresholds
  and consecutive-failure confirmation. Existing ordinary quality rules have
  zero-valued new thresholds and retain their previous interpretation.
- Mature-provider `key_probe` mode derives balance from existing linked-account
  probe snapshots rather than console credentials.

### Migration and dependency delta

The only added migration is
`backend/migrations/444_mature_providers_key_probe_auth_mode.sql`. It expands the
existing auth-mode check constraint to allow `key_probe` alongside `token` and
`password`; it does not rewrite existing provider rows. Compatibility with both
old executables was verified on the restored shared database as described below.

`backend/go.mod`, `backend/go.sum`, and the vendored BEpusdt module manifests and
lockfiles are unchanged. BEpusdt's `app/model/rate_policy.go` does change.
Frontend package/lock inputs are imported from upstream without local dependency
edits: the parse5 override selects 8.1.1 and the lock moves entities to 9.0.0.
The latter requires Node >=20.19; the project already requires Node >=22.
Required third-party source, lockfiles, build resources and incoming image assets
remain part of the release source, including files ignored by older ignore rules.

## Required mixed-MS.92/MS.94 compatibility overlays

### API-key daily counters: retain the published protocol

MS.92 and MS.94 use the same PostgreSQL `api_keys` daily usage/window columns and
Redis `apikey:rate:<keyID>` hashes. They have no protocol-version discriminator.
A new calendar reset and an old elapsed-window writer can overwrite each other's
fresh charges despite row locks or atomic Lua execution. Single-slot deployment
is therefore not permission to activate the calendar change.

MS.94 retains the **exact published** daily SQL predicates and anchors in the
API-key repository, transactional billing, regional rollover and video admission,
and the exact published Redis script body and six-argument calling convention.
The Redis script identity is `524c1ab1a8c42dfc8c7e4d2392c2f1675e7a8edd`.

Important existing asymmetries are intentionally preserved, not silently fixed:

- Reads use elapsed 24-hour expiry; nil starts read as expired.
- SQL increments preserve existing usage at a nil start and initialize the anchor
  with database-local `date_trunc('day', NOW())`; automatic resets leave nil starts
  and their usage untouched.
- Redis uses its original actual-time anchor. Delayed updates and missing-hash
  handling retain the published behavior.
- Cache refill, invalidation and queued writes are not claimed to be an atomic
  DB/Redis transaction. Normal-mode admission retains the published expiry reset
  and invalidation path. The new DB-only daily shortcut is deferred because it
  bypasses that path while standard direct settlement still queues cache charges.
  Existing explicit simple-mode enforcement and fixed-charge checks remain.
  Staged receipt delivery and simple-mode settlement independently invalidate the
  hash; they are not the queued-settlement scenario covered by the new regression.

The independent daily-only manual reset, 5h/7d separation, stale-field protection
and quota snapshots remain. API/UI reset times follow the key's actual server
window; they do not promise a global Beijing-midnight reset or invented retry
interval. Calendar helper functions remain unused by active shared-counter paths.
Calendar activation is deferred until an explicitly authorized coordinated upgrade
of every writer/reader and rollback path sharing these counters.

### Login CAPTCHA: explicit positive opt-in only

Missing, unreadable, empty, malformed or non-finite
`turnstile_login_exempt_threshold` means **0 / disabled**, not upstream's implicit
100 threshold. A positive finite explicitly configured threshold remains supported.
An unrelated settings save leaves an omitted threshold untouched, including its
absence. The actual admin UI now submits the threshold only when intentionally
changed since its last successful load/save, so a stale tab cannot replay a
positive exemption after another administrator disables it. Failed saves retain
explicit edits for retry. No production setting values or seed data are changed.
This preserves existing deployments' CAPTCHA requirements rather than silently
granting an exemption based on past recharge totals.

### Notification accounting: retain the published send-success sequence

Even with optional email protection off, upstream's new `PrepareNotifyCode` would
charge a shared integer rate counter before delivery and track reservation IDs in
its new `:charges` companion ledger. MS.92 increments only the integer counter
after successful delivery. If an old successful send interleaves with a new failed
send, ledger rebasing cannot recover reservation ownership, so the failed send can
remain charged. Same Redis key types are not proof of compatible semantics.

MS.94 therefore uses the published sequence:

1. Check existing notification cooldown and user limit.
2. Deliver the notification verification email.
3. Save its code on the existing notification verification key.
4. Increment the existing user-rate integer counter after a successful save.

SMTP failure does not save a code or charge that legacy counter. Post-delivery
save failures and logged counter failures retain MS.92's behavior. This retains
the existing non-atomic race; it does **not** claim the upstream atomic improvement
is active. `PrepareNotifyCode`, its companion ledger and their direct repository
tests remain in source, but no production sender calls that API. Activation is
deferred until a coordinated Redis-sharing upgrade. No compatibility setting,
state migration, or new global enable flag was introduced.

### Missing strict patrol is disabled and read-only

A missing `smart_ops_strict_quality_patrol` setting returns the disabled default
from the admin read path. The periodic sync returns before consulting plans: it
does not create, update, pause, retire or delete any plan merely because the new
setting does not exist. Explicitly configured behavior remains upstream behavior.

## Shared-state activation and deployment gates

The upstream release warning is explicit:

> Upgrade every instance sharing Redis to this release.

This source integration does not waive that instruction. A single-slot exception
requires the compatibility overlays above **and** successful restored-state,
mixed-reader/writer and rollback validation. Source review alone is not a passed
deployment gate.

The complete incoming backend path inventory was reviewed for direct Redis
commands, cache shapes, shared SQL/JSON and schedulers. Beyond quota handling, the
direct Redis changes are the email cache/limiter and notification ledger. Existing
verification, notification, reset-token, cooldown and attempts key formats remain;
reset-token and attempts script bodies retain their published storage contract.
WebSocket handshake cooldown and its setting cache are process-local; email task
queues are in-process, not a new cross-version serialized queue.

For the mixed-version/old-rollback interval, the following boundaries are mandatory:

| Capability | Absent/default behavior and activation boundary |
| --- | --- |
| Email-code protection | Missing/off policy is disabled; it does not write the new `email_code:{protection}:` namespace. TOTP keeps the old plain-email verification key. Explicit policy enablement needs valid limits and revision-checked settings, but **must not occur while old peers remain**: old peers neither enforce the limiter nor understand scoped TOTP keys. Corrupt policy fails conservatively rather than silently disabling an enabled policy. |
| Strict quality patrol / new quality fields | Missing patrol setting is a no-op. Enabling requires explicit valid groups, model, samples, thresholds and schedule. Do not enable patrol or create rules using strict thresholds/confirmation while old schedulers or rollback consumers remain; old code ignores those JSON fields. |
| Mature-provider `key_probe` | The expanded constraint is additive; existing token/password rows are unchanged. Creating/changing a provider to `key_probe` is explicit and validated for Sub2API providers. Defer it during mixed/rollback operation because old management does not implement the mode. |
| Qufu payment provider | No provider instance is created automatically. Configuration/activation and new payment snapshots are explicit. Defer use until all callback/recovery/rollback consumers understand Qufu. |
| Recharge fee waivers | Missing thresholds parse as 0, disabled; partial updates only write supplied thresholds. Do not enable these new business rules on mixed peers, which would quote different fees. |
| BEpusdt `c2c_dual` | Existing sources retain their prior path; dual mode requires explicit valid rate-policy selection. Defer selection until the companion service and rollback image understand it. |
| WebSocket ingress mode | Missing new mode honors an existing legacy boolean; if neither exists, upstream `auto` applies. Setting/cache changes are not Redis schema changes. A new explicit mode is not understood by old peers, so do not use it to assume fleet-wide behavior during the mixed interval. |

There is no runtime fleet-version detector in this patch. Existing explicit
administrative validators do not prove that every peer supports a new feature.
Operationally verify these new settings/modes are absent or inactive and prevent
their activation during the mixed interval. If that boundary cannot be maintained,
**stop before deployment** and obtain a coordinated-upgrade decision; do not
mutate production policies to force a compatibility test to pass.

## Published custom behavior retained

- Frozen per-request customer cache classification, cache reduction/exemption
  whitelist, customer-visible usage/fees/history agreement and original account
  procurement evidence. Administrative procurement/original audit stays private.
- Small-input account gates and fail-closed handling of opaque, media or uncertain
  inputs, with existing session/dispatch protections.
- OpenAI/Anthropic cache-bucket distinctions, native/Gemini adapters, compaction,
  and audio/image cached-token fields. Unknown media/cache intersections must not
  invent independently priced media usage.
- Per-turn WebSocket usage projection remains associated with settlement through
  native, passthrough and HTTP bridge paths. No unpublished stream-recovery patch
  was imported.
- Existing latency/TPS/cache UI customizations.
- Historical migration name/checksum recognition, without journal rewriting or
  replay. Deferrals of 398 (`drop_user_traffic`), 399
  (`remove_oauth_429_model_blocks`) and 400 (`drop_request_diagnostics`) remain.
  Video bindings remain `video_task_history`, not legacy custom `video_tasks`.
- Supervisor PID 1 SIGUSR1 forwarding to active/draining workers and pending
  maintenance refresh on READY, without substituting a reload/restart.
- Required third-party source, fixtures, lockfiles, resources and published
  release history. Unrelated shared-workspace changes are not source inputs.

## Executed verification

The final source-bound results supersede the earlier candidate-only status:

- Frontend: 746 files, 7,849 passing tests and 53 skips; lint had zero errors and
  one unused-id warning; typecheck/build passed with 364 assets. The final two
  backend contract-fixture corrections changed expected CAPTCHA defaults from
  100 to 0 and did not change frontend inputs.
- Linux full unit and nested BEpusdt checks: 59,812 passes, 1,199 skips, 97 passing
  packages, no failures or OOM. Dedicated race checks: 874 passes. Independent
  test fixtures were serialized with `-parallel=1` because their existing global
  Gin-mode writes race; the detector and each test's internal concurrency stayed
  enabled. This is not a claim of full parallel-suite stress.
- Lifecycle race: 2,267 passes and two skips. Schema and compilation passed.
- Real isolated PostgreSQL/Redis integration: 97 passes across four packages and
  all 22 required top-level/method checks. These used a synthetic integration
  database; they are separate from the restored application-image rehearsal.
- The complete production backup was restored: 358 tables, no invalid indexes,
  226 archived files plus four explicit excluded-directory contracts, and a
  checked real Redis RDB. Cross-domain online backups are not atomic.
- Restored image sequence: MS.91 → MS.92 → candidate → MS.91 → MS.92 → candidate,
  retaining synthetic API-key/profile writes and the same restored Redis.
  Migration 444 apply/check/reapply/check succeeded; historical journal rows and
  the exact 398/399/400 deferrals were preserved. Actual PostgreSQL DDL recorded
  45-second statement and 1-second lock limits. MS.92 application writes succeeded
  before (5), during (5), and after (3) DDL.
- All six phases verified the real image entrypoint, bound authentication, and
  maintenance transitions on the same worker. Five Redis-cache handoffs covered
  v39→v40, v40→v40, v40→v39, v39→v40 and v40→v40. Published version mismatches
  deliberately refill from the database; same-version handoffs read without
  rewriting. Every common authorization field was retained; the synthetic group's
  new 8K-price field remained NULL.

Earlier Windows/platform/timing failures and fixture-diagnostic failures remain
recorded; they are not counted as passes. Full-role fixture jobs were **not**
disabled: blocked external egress caused known failed-probe bookkeeping on twenty
copied accounts. Only seven identified probe-result fields and their accompanying
update timestamps were separately checked. All actual credentials, rates,
concurrency/priority/expiry controls, other extra fields, settings and groups
remained protected. This fixture classification is not a production policy waiver.

The original final rehearsal inventory observer swallowed an exception and its
75-record snapshot was not persisted. That failed receipt was preserved. A separate
recovered-verification receipt certified the completed functional evidence,
protected Sub/data/proxy dependencies and exact owned fixture contracts. Following
an explicit user scope decision, unrelated concurrent mall lifecycles were logged
without being reverted or treated as Sub failures. No missing snapshot was invented.

## Deployment and publication boundary

Only idle `sub-ms-9009` was replaced with immutable image
`sha256:433ff84d794b1c6b0bbcc53e90c7e877a5fcfb6a811a4d72e96ffc5a713bb192`.
Production migration 444 was applied once by a bounded separate runner; application
startup uses the image's `DATABASE_MIGRATION_MODE=validate` default. Every other
role/job/environment setting was retained. In particular, the legacy
`RUNTIME_DISABLE_BACKGROUND_JOBS` environment variable is not implemented by the
application and must not be described as disabling jobs.

The unchanged entrypoint normalized the uniquely owned maintenance marker from
root ownership to runtime UID/GID 1000:1000. Its device, inode, mode and unique
content were unchanged. A narrowly recorded reconciliation finished the existing
transaction without another migration, redeployment, chmod/chown or proxy action.
The application left maintenance, and all 364 assets plus bounded 768 KiB invalid-
credential requests through 9009, standby 18081 and active 18079 passed. No inference
was called. The active 9010 container, start time, configuration, routes, proxy
permissions and production business policies stayed unchanged. Traffic was not switched.

Complete source/build manifests, sanitized results and the immutable build recipe
are versioned under `.releases/2.32.3-riyue-ms.94/`. Build-source, runtime-manifest,
publication-source and Git-commit identities are distinct. The runtime source
manifest is `9c00a4168ca607c8936ef3564c11eb5abb80d8c029ab657f5b1cb11ec1e53522`;
the deployed binary is `68288abb4a66cbf8040773a5f18a6a6a912a80e8cbcca14f89ee36ee9f377b46`.
The publication commit contains this metadata update, not a runtime-code change.
GitHub remote verification and conservative post-upgrade cleanup are recorded
separately; a publication/cleanup failure does not justify rolling back a healthy app.
No live database or Redis restore is part of application rollback.
