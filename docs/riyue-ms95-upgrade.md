# Sub MS.95 — official v2.32.4 integration and 9010 release

**Released on 9010 at 2026-12-26 16:46:43 Beijing time, with final application
acceptance at 16:50:29.** The running build revision is
`fa574359e26cc6e6dd562c4fe5316b5e1b56cb4a`, image
`sha256:271b50a0903ed2fdac2bd84d4bdcbd20f0e9364298464d773960d43abd992811`.
9010 is healthy and has exited maintenance. The operator controls traffic switching.
9009 retained its original image, container, configuration and startup time.

The frozen source passed 60,147 Linux unit tests with 1,200 skips, 1,267 focused
race tests, 2,332 lifecycle race tests with three skips, the schema check, 130
isolated integration tests, and 7,939 frontend tests with 53 skips. Frontend lint
reported zero errors and one existing warning. Type checking, production build,
374 served-asset checks and three 768 KiB invalid-authentication requests passed.

The fresh 5,282,187,968-byte PostgreSQL backup, Redis snapshot and 226 application
and configuration entries were restored and verified in isolation. The actual
MS.94 peer remained running through all seven migrations and 30 overlapping
metadata-write rounds. Candidate, MS.92 rollback and candidate target phases
completed, together with six shared v40 authentication-cache handoffs. Production
history now contains 577 entries. Migration limits were verified against actual
DDL with a 45-second statement timeout and one-second lock timeout.

An initial rehearsal stopped because its policy collector keyed security secrets
by row ID. A hash-bound continuation verified the exact synthetic identity changes
and corrected the collector to use the natural key. Both attempts are retained.
All final coexistence gates and protected dependency checks passed.

The accepted MS.94 restart limitation remains material. Its strict validator
rejects these seven new history entries on a future startup. This release keeps
9009 running and leaves traffic switching to the operator. The mixed-version
guards documented below retain the shared protocols and defer incompatible new
subsite pricing writes, automatic affiliate reversals, IPv6 allocation and group
failover activation. The release source and measured results are preserved in
`.releases/2.32.4-riyue-ms.95/`. Cleanup has its own completion receipt.

The remaining sections preserve the merge-stage record and its historical status.

## Status and exact inputs

**Source candidate only; not deployed or published by this merge task.** Application
builds, tests, restored-state rehearsals, production operations, version-uniqueness
checks and GitHub publication are owned by the release coordinator. Syntax checks
and source retention are not deployment approval.

| Role | Exact source |
| --- | --- |
| Complete published MS.94 / ours | `61a0b0776415df3b1345ce2281e52bcc8ba5c8d4` |
| Official v2.32.3 / explicit base | `a2f36b52dff6d5e4438980a2de3eb75400e255e2` |
| Official v2.32.4 / incoming | `7a7f5227413ca4802d6cf4843235ec1bfe5251ab` |
| Candidate VERSION | `2.32.4-riyue-ms.95` (global uniqueness remains a coordinator gate) |

The owned independent repository is
`F:\code\AI\sub9007\.release-work\subms3-ms95-20261226\source`.
Its HEAD remains the published MS.94 commit above. Neither the shared checkout's
unpublished work nor the separate MS.93 stream-recovery candidate `e71e0985` is an
input. No MS.93 timestamp/stream-recovery patch was imported.

Integration uses explicit per-file three-way inputs, not an unrelated-history
merge, blanket ours/theirs selection or replacement of the custom tree. The
upstream delta has **364 paths: 282 modifications and 82 additions**, with no
removed paths. Thirty paths overlap published customizations. Twenty-seven merged
textually; three required explicit hunk resolutions:

- `backend/cmd/server/VERSION`: retain incoming 2.32.4 and the requested MS.95 suffix.
- `backend/internal/service/openai_gateway_forward.go`: keep incoming failover
  evidence/completion resets before local admission, followed by the published
  cache-usage projection setup, finalization and settlement-result association.
  Keep all other incoming fixed-egress, regional-hold and DeepSeek replay changes.
- `backend/internal/service/strict_quality_patrol.go`: both sides implement the
  same missing-setting disabled read and early no-op. Keep the published comment;
  retain both published and incoming regressions. No plan reconciliation is added
  for an absent setting.

Every overlap was reviewed individually. The remaining clean merges combine
small-input/cache administration, customer/procurement projections, quota-window
contracts, CAPTCHA save omission, notification accounting and UI fields with the
incoming changes rather than dropping either side.

The original 42,533 tracked files include **31,658 files under `.releases/`**.
Published release history and all non-overlapping custom source remain present.
Canonical Git blobs and unchanged working-file bytes are checked separately:
Windows `core.autocrlf=true` explains some checkout CRLF bytes and is not changed.
The merge leaves the index, HEAD, tag inputs and repository configuration alone.

Machine-readable per-path inputs, decisions, final hashes, ignored-source checks
and retention receipts are outside the source under
`F:\code\AI\sub9007\ops\reports\subms3-ms95-20261226\merge.json`.
The task-owned implementation is
`F:\code\AI\sub9007\ops\subms3-ms95-20261226\source_merge.py`.
The existing source inventory and peer-journal proof are not overwritten.

## Published MS.94 contracts retained

The full MS.94 compatibility rationale remains in `docs/riyue-ms94-upgrade.md`.
MS.95 preserves it rather than silently reverting to official defaults:

- Frozen per-request customer cache classification, reduction/exemption whitelist,
  agreement among downstream usage, customer history and customer fees, and
  original upstream procurement evidence. Procurement/original audit stays on
  administrative surfaces, not customer DTOs.
- Small-input account selection and dispatch gates, complete-input/media/opaque
  fail-closed handling, session/fixed-owner restrictions and the eligible HTTP
  bridge fallback after native-WS small-input exhaustion. The fallback does not
  waive either account's small-input gate.
- OpenAI/Anthropic cache-bucket differences, native/Gemini/compaction adapters,
  image/audio cached-token evidence, and unknown-media safeguards. Per-turn WS
  projection and settlement association remain across native, passthrough and
  HTTP-bridge paths; strict WS passthrough protections remain.
- The published **rolling 24-hour SQL and Redis protocol**, including its existing
  nil-anchor asymmetries and six-argument Redis update convention. The retained
  Redis script SHA-1 is `524c1ab1a8c42dfc8c7e4d2392c2f1675e7a8edd`.
  Normal-mode admission still resets expired windows and invalidates cache;
  the upstream DB-only daily shortcut and Beijing-calendar reset are not activated.
  Existing explicit simple-mode and fixed-charge checks remain.
- Independent manual daily reset, 5h/7d separation, stale-field protection and
  ownership-scoped snapshots remain. `reset_1d_at` and UI polling use the actual
  server window, not an invented midnight or retry interval.
- Missing/invalid CAPTCHA exemption threshold stays **0 / disabled**. An unchanged
  admin UI value is omitted from saves, preserving the stale-tab/failed-save
  behavior and explicit positive opt-in semantics. No production setting is seeded.
- Notification verification retains successful send → code save → legacy integer
  counter increment. New reservation-ledger code remains source but is not made
  the production send path. Existing non-atomic behavior is not relabeled atomic.
- Missing strict patrol remains disabled and returns before plan access.
- Historical migration names/checksums and the exact 398/399/400 deferrals remain;
  no journal entries are hidden, rewritten or replayed. Video bindings remain
  `video_task_history`. Candidate migration validation stays normal/strict.
- Supervisor PID 1 signal forwarding and pending maintenance refresh on READY,
  original source fixtures, local dependency patches, embedded resources and
  required lockfiles remain. No restart/reload substitute is introduced.

## Incoming features retained, not indiscriminately deferred

All incoming source is integrated, including subsite distribution/markup/personal
pricing, native IPv6 fixed egress, scheduler/priority changes, opt-in API-key
cross-group HTTP Responses failover, DeepSeek compaction/history-image changes,
video automatic audio selection, affiliate refund reversal, recharge accounting,
and related administration/UI/tests.

The frontend manifest and lockfile are imported exactly, including Axios 1.21
and the es-toolkit override. Backend and nested BEpusdt module manifests,
lockfiles and already-published local dependency changes are retained.

All three incoming runtime Dockerfile changes and the entrypoint change are kept:
`iproute2`, `libcap`, `setpriv`, the `ip` file capability and conditional inheritable
NET_ADMIN setup. **This source merge does not add production container capabilities,
set an IPv6 prefix, allocate an address or change a proxy binding.** Building the
new image is not authorization to enable IPv6 egress in the running deployment.

### Seven new migrations, exact upstream content

| Migration | Effect requiring validation |
| --- | --- |
| `445_group_subsite_distribution.sql` | Group distribution flag (default false) and optional purchase-floor multiplier. |
| `445_native_ipv6_egress.sql` | IPv6 address uniqueness plus proxy/account/shadow ownership and guard triggers. |
| `446_subsite_markup_rate.sql` | Nonnegative default site markup column. |
| `447_subsite_group_markup_override.sql` | Optional per-group markup; legacy purchase column retained. |
| `448_subsite_user_group_rates.sql` | Personal site/user/group rate table. |
| `449_subsite_legacy_pricing_nullable.sql` | Allows legacy purchase/sell columns to be NULL for new writers. |
| `452_affiliate_rebate_reversal.sql` | Reversal source/base fields, index and documented `reverse` ledger action. |

Both distinct `445_*` filenames are intentional upstream inputs. Their migration
names/checksums must remain visible to normal validation.

### MS.94 full-writer coexistence follow-up

The coordinator's current preflight reports an enabled balanced priority policy
with positive weights summing to 100; affiliate rebates enabled at 2%, zero freeze
hours and 987 existing ledger rows (921 accruals, 66 transfers, no reversals), all
with `frozen_until=NULL`; subsites enabled but no offers or domains; no IPv6 proxy
rows or configured prefix; and no new failover/IPv6-auto-assign setting. These are
coordinator observations, not live checks performed by this source task. They do
not justify changing production policies or assuming future writes are harmless.

The candidate therefore adds a small **immutable release-local coexistence guard**
in `backend/internal/service/ms94_coexistence.go`. There is no database setting,
environment override or test-only runtime bypass. Removing it requires a separately
validated coordinated upgrade. The original incoming implementations, migrations,
dependency/security changes and container runtime changes remain in source.

- **Priority:** only new saves canonicalize `quality` → `experience` and `cost` →
  `profit`, whose preset vectors are identical and accepted by MS.94. Saves require
  a positive stored weight sum for every mode. Reads do not rewrite the live policy
  or substitute weights; balanced round-trips unchanged. The published
  `UseUpstreamTokenCost` applicability boundary is retained, including scheduler
  forcing. The independent new upstream scoring algorithm remains.
- **Affiliate reversal:** both public automatic reversal entrypoints return zero
  without touching the repository during coexistence. Refund/admin/lottery balance
  changes, positive accruals and ordinary transfers remain normal. Payment reversal
  returns before opening its optional transaction, preventing false success/failure
  reversal audits. New reversal planning/persistence remains separately testable.
  No `reverse` rows or production policy rewrites are introduced by the guard.
- **Thaw lock protocol:** the active `thawFrozenQuotaTx` function is restored exactly
  to published MS.94: ledger UPDATE first, profile UPDATE second. Its function SHA-256
  is `a2a11c96bd3bbdbd2797960626a07f77ab55b4a453a63a0b088d16cfbb63ad48`.
  This matters even though today's rows have no frozen timestamp: a future freeze
  and thaw would otherwise deadlock against the old writer's inverse order.
  The upstream profile-first reversal lock is retained only inside the inactive
  reversal operation. Additive `base_amount` recording is preserved.
- **Subsite pricing:** new `AuthorizeGroups` writes are rejected before SQL, so the
  candidate cannot create NULL legacy purchase/sell prices. New owner markup and
  override mutations, including the writer that zeros legacy prices, are rejected.
  Alternate site-markup/personal-rate setters and a new markup override submitted
  through the legacy edit endpoint are also rejected. The sole production
  `subsite_groups` insertion path was checked; site opening does not insert offers.
  Read-only catalog/UI/calculation code remains; ordinary brand/domain/status
  operations and the existing explicit-price edit endpoint are not globally disabled.
  No pricing backfill or silent rate change is invented. Current zero offers avoids
  claiming compatibility for an existing active catalog; do not introduce a new
  mixed-version pricing workflow through the old management peer either.
- **IPv6 and cross-group failover:** public IPv6 allocation and auto-assign enable,
  and settings writes enabling cross-group failover, return the explicit temporary
  `MS94_COEXISTENCE_UPGRADE_REQUIRED` conflict before new shared state is written.
  Auto-assign disable and unrelated/omitted settings updates remain possible.
  Allocation through account creation/duplication still reaches the guarded public
  allocator. Full internal allocator and failover logic remain for independent tests.
  No production prefix, capability, firewall, setting or proxy is changed.

The MS.94 auth-cache v40 contract and retained custom scheduler metadata are not
changed by this follow-up. The previously documented MS.94 opt-in boundaries still
apply; this is not a blanket deferral of unrelated upstream improvements.

Shared PostgreSQL/Redis reader/writer checks on restored state remain mandatory.
The old process remains a **running full writer**, not a disabled job or read-only
peer. The guard is not a fleet-version detector and cannot control an independent
old administrator's writes. Existing behavior and activation boundaries must be
checked by the coordinator, without changing live business policies to force a pass.

### Focused regressions added, not yet executed

- Actual saved priority JSON parsed with MS.94's mode/weight rules, alias vector
  equivalence, balanced round-trip, zero-sum rejection without a write and scope-false.
- Public reversal deferral without repository access/ledger rows, normal real admin
  and order-refund balance deductions/idempotency, no false reversal audit, and
  separate positive tests of the retained planner/repository implementation.
- Exact published thaw-function identity, plus a real PostgreSQL interleaving:
  the old SQL holds its ledger row; the candidate thaw waits there; the old writer
  must still acquire its profile and commit without an inverse-lock cycle or a
  duplicate thaw. This SQL-protocol fixture does not replace actual-image rehearsal.
- New offer/owner/personal pricing rejection without SQL, retained legacy explicit
  price update and direct tests of the inactive new authorization/owner SQL.
- Public IPv6 allocation/enable and HTTP failover-enable rejection, while retaining
  separate allocator/failover implementation coverage and safe disable behavior.

The original `merge.json` is immutable evidence of the initial merge. Follow-up
paths, before/after hashes and source-only checks are recorded separately in
`F:\code\AI\sub9007\ops\reports\subms3-ms95-20261226\merge-followup.json`.
No newly added or changed application test is claimed to have passed here.

## 9009 restart limitation and requested deployment boundary

The coordinator's actual-image proof in `peer-journal-proof.json` shows the
published MS.94 image succeeds with the original journal and **exits with unknown
migration errors after the seven new journal rows are present**. That check used
synthetic journal entries only; it is not a passed full-DB compatibility rehearsal.

The user's current boundary is to upgrade/deploy **9010**, leave **9009 unchanged
and RUNNING**, and manually switch traffic to 9010 with **no automatic fallback to
9009**. Accordingly, MS.94 restart validation after the new migrations is a known
limitation, not a promised rollback route. An unexpected 9009 process/container
restart after migration must not be assumed to succeed. Running-process DB/Redis
compatibility is still a required gate. The known restart limitation is not itself
a claim that the existing MS.94 process cannot keep running under the user's
explicit keep-running/no-old-fallback plan.

This merge does not patch the old MS.94 executable, relax candidate validation,
remove migration history, restart either slot or change traffic. Any deployment,
recovery plan, post-upgrade cleanup and source publication require separate
coordinator evidence. A healthy deployed application must not be rolled back merely
because later GitHub publication or cleanup fails.

## Source-only checks performed

The first three items below belong to the immutable initial merge receipt, before
the coexistence follow-up. Follow-up formatting/retention/diff checks and final
hashes are separate in `merge-followup.json`; application tests remain unexecuted.

- `gofmt` parsing/formatting of all 228 incoming Go paths: passed; no formatting
  changes beyond the explicit merges were needed.
- 113 JSON, JavaScript, TypeScript/Vue script-block and shell syntax checks: passed.
  TypeScript stripping uses Node built-ins followed by `node --check`; source is
  not imported/executed. Vue templates and types are not compiled by this check.
- Exact retained-file/contract checks, conflict-marker scan, ignored-source review
  and `git diff --check` are recorded in `merge.json`.

**No application unit/integration/race tests, build, package installation, remote
operation, staging, commit or push was performed by the source merge task.**
Deployment health, live compatibility, cleanup and GitHub publication remain
separate pending release results.
