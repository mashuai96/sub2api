# Video Upgrade and Local Acceptance

Scope: local `sub_ms` and an isolated WSL/Docker deployment only. No production
connections, changes to 9009/9010, GitHub push, or paid generation are implied.

The current local version is now `2.20.1-riyue-ms.4-video-local`. Its price
validation fix, reference1.5x checks and six paused YY2IMG accounts are documented
in [the follow-up release](VIDEO_REFERENCE_PRICING_20261109.md). The original
ms.3 identities and acceptance evidence below are retained as historical records.

## Progress

- [x] Batch 1: explicit request support, per-model capability profiles, strict
  pricing, audio/reference pricing conditions, recoverable public states.
- [x] Batch 1 verification: provider contracts, parsing, price/hold consistency,
  state transitions, existing usage/Fast regressions.
- [x] Batch 2: separate polling/transfers/settlement, backoff, bounded file
  transfer, task operations and configuration guards.
- [x] Batch 2 verification: isolation, concurrency, restart, recovery, resource
  limits, authorization and existing behavior.
- [x] Batch 3: upstream templates, local deployment and acceptance automation.
- [x] Local acceptance: migration, application health, synthetic upstream,
  object storage, download, billing, failure, idempotency, restart and UI.
- [x] Release cleanup and preservation checks.
- [ ] Real upstream acceptance: requires selected providers, credentials and
  an explicit cost ceiling. Synthetic tests are not provider certification.

## Compatibility Boundaries

Keep persisted usage TTFT/duration, v2.19.4 details/colors, API-key Fast policy,
native media routes, and ordinary text routing intact. New video behavior is
limited to the unified async task path. Existing stopped containers and all
unrelated services/data are retained.

## Acceptance Evidence

Completed on 2026-11-09. This is a local simulation release, not a production
release or a claim of compatibility with every advertised domestic model.

## Local Runtime

| Item | Verified value |
| --- | --- |
| Application | `http://127.0.0.1:19090` |
| Task operations | `http://127.0.0.1:19090/admin/video-tasks` |
| Local administrator | `admin@sub-ms.local` |
| Password | `LOCAL_ADMIN_PASSWORD` in ignored `.build/video-local/local.env` |
| Version | `2.20.1-riyue-ms.3-video-local` |
| Source base | `e514b22959935eff7f790c08f0310eb7e5957d9e`, plus the uncommitted video changes |
| Embedded commit | `e514b2295-dirty` |
| Current image | `local/sub-ms:video-batches-20261109-r1` |
| Current image ID | `sha256:823add33c2cdbea1706f72d3c60da3699cde926eb40df4af96032065d32e9cf3` |
| Retained rollback image | `riyue/sub2api:2.20.1-ms.2` |
| Rollback image ID | `sha256:37481f09a0daec3a03feda796fe17b8fa8591a345845ae869f7e71a03db2b6bc` |

The running binary and retained `.build/sub2api-video-batches` share SHA256
`91de597c3e92e02e9a4d109b342d92cc5bfec07eeb7b5589eb90dfac59a7cab7`.
Source-file, frontend-asset and evidence hashes are retained in ignored
`.build/video-local/source-manifest-20261109.json` without credential contents.

Six local containers provide the app, PostgreSQL, Redis, private S3-compatible
storage, synthetic upstream and fixed-target ingress. The core services belong
only to an internal Docker network; only ingress also joins the entry network.
Published ports are loopback-only. No production database, Redis, credentials,
reverse proxy, WAF or upstream inference was used. The 22 pre-existing local
containers, including stopped containers, remain unchanged.

## Completed Batches

### 1. Request And Price Contracts

- Per-model capability restrictions, strict JSON/multipart input validation,
  reference media and explicit audio choice.
- Explicit prices: missing is unsupported, `0` is deliberately free. Ordered
  rules can match input mode, reference-video presence and audio selection.
- Frozen request and pricing snapshots; admission hold and final billing use
  the same accepted policy. Actual cost beyond the hold requires review.
- Existing native media pricing/routes, usage timings/colors and Fast policy
  remain separate from the new unified task workflow.

### 2. Recovery And Operations

- Migration `341_video_work_queues.sql`, following integration migrations338-340.
- Durable polling/storage/settlement queues, independent worker pools4/2/2,
  retry backoff10-300seconds and review after8 transfer/settlement failures.
- Public GET is read-only. Unknown submit results are not blindly resubmitted.
  Review retains its reservation until explicit reconciliation.
- Admin task search/filter/pagination, automatic refresh, audit trail and
  guarded retry/provider-ID attachment/resolve-without-charge operations.
- Active-task account credential/proxy/deletion guards and retained-storage
  configuration guards. Backup S3 edits are conservatively guarded as well.
- Two streaming transfer slots,200MiB limit,32KiB copy buffer and temporary
  files unlinked while open on Linux; S3 upload uses a reader. Legacy custom
  storage fallback is capped at8MiB.

### 3. Adapters And Acceptance

- Six synthetic protocols: `json_video`, `openai_video`, `seedance_ark`,
  `wan_video`, `minimax_video` and `grok_video`.
- Native Wan template is restricted to `wan2.7-t2v`; MiniMax to the validated
  `MiniMax-Hailuo-2.3` dimensions. See the provider guide for exact boundaries.
- Local Compose, simulated upstream/storage faults, real PostgreSQL tests,
  UI checks, restore/rollback rehearsal and release-preservation evidence.

Acceptance also caught and fixed three integration bugs: wrong-platform Grok
configuration, missing video eligibility in redacted scheduler snapshots, and
false stale-account rejection after harmless last-used updates. Admission now
checks an account connection fingerprint under its database lock; changing real
credentials or proxy still invalidates admission.

## Test Results

Counts below include test/subtest events and overlap between focused runs. They
must not be summed or described as a full-repository test pass.

| Check | Actual result | Local evidence |
| --- | --- | --- |
| Video/SubMS services and routes | 389 pass,0 fail | `.build/video-batches-final2-go.jsonl` |
| Expanded final scheduler/service/routes | 429 pass,0 fail | `.build/video-batches-scheduler-service-final.jsonl` |
| Repository unit tests | 192 pass,1 environment skip,0 fail | `.build/video-batches-repo-final2.jsonl` |
| Race tests | 155 pass,0 fail | `.build/video-batches-race-final2.jsonl` |
| Actual PostgreSQL | migrations twice, atomic billing/holds/guards/reconciliation passed | `.build/video-local/sub_ms_video_test_mw9byaqq.log` |
| Frontend | 164 focused tests,3 locale tests,typecheck/build passed | Local test outputs and built assets |
| Account/group settings UI | 6 scenarios,1440/390/320px | `.build/video-port-ui/settings` |
| User/admin usage UI | 8 scenarios,1440/768/390/320px;876ms retained | `.build/video-local/usage-ui-final/result.json` |
| Live task operations UI | 3 widths,guarded actions and browser download | `.build/video-local/operations-ui/result.json` |
| End-to-end simulation | 15/15 passed | `.build/video-local/acceptance-mw9c1oso.json` |
| Full restore and old/new read compatibility | passed | `.build/video-local/rollback-mw9c8iun.json` |

The 15 E2E cases cover all six submit/status/transfer/download/single-debit
paths; ownership/admin authorization; rejection before submission; zero pricing
and1.5x reference/audio pricing; concurrent idempotency after a65-second scheduler
refresh; failure refunds; storage503 recovery without resubmission; unknown-submit
reconciliation; excess-cost review before download/debit; application restart;
text Responses/Chat streaming/nonstreaming and Fast billing. Final run checks
found0 duplicate charges,0 pending tasks and0 frozen balance.

Thirty concurrent read-only status polls completed in46ms total in this local
run. This is a functional check, not a production throughput guarantee. Four
synthetic text requests retained `priority` billing despite upstream `default`,
with one `$0.000077` usage charge per request.

Signed browser download returned200 and1,048,600bytes. The fixture is an
MP4-shaped synthetic binary: it validates authorization/transfer, not real
video generation, codec playback, content quality or vendor billing.

## Restore And Rollback

The full synthetic database dump was restored into a separate database. Both
ms.2 and the current candidate started and read users/groups/usage; the candidate
also read video operations. Balance, frozen funds, usage, task and migration
counts remained unchanged. The original local database was not overwritten.

- Retained backup: `.build/video-local/full-synthetic-mw9c8iun.dump`.
- Size:1,006,017bytes.
- SHA256:`e487aad2bde8c48feaaaea76167b2fd3293d3df142b0f494a9c41e6309b2b288`.

This verifies schema/read compatibility, not that ms.2 can process new video
queues. Drain or reconcile all video tasks/reservations before a real rollback
to ms.2. Never revert the shared database or discard usage to roll back a binary.

## Cleanup

Only `docker builder prune --all --force` was run, after checking no builds were
active and reviewing the fresh local plan. No containers, volumes, images,
backups, source artifacts, logs or database records were deleted.

| Exact Docker storage filesystem observation | Before | After |
| --- | --- | --- |
| Available bytes | 961,769,754,624 | 981,503,303,680 |
| Used bytes | 64,339,066,880 | 44,605,517,824 |
| Total bytes | 1,081,101,176,832 | 1,081,101,176,832 |

Actual free-space increase:19,733,549,056bytes, approximately18.38GiB. Docker
reported23.15GB of cache removed; those figures describe different measurements
and are not added together. This is free space inside Docker's filesystem, not
a claim that Windows compacted the WSL virtual disk file.

All28 container IDs/start times/configurations/routes/health states,31 image
identities/tags,272 volumes, local Compose/environment hashes and the verified
backup hash were preserved. Build cache is now0B. Before/after evidence and
the exact reviewed plan are retained in `.build/video-local/cleanup-*-20261109.json`.
The script normalizes only version-log timestamps and mount ordering, not values.

## Remaining Gates And Limitations

- User selected simulation first. Real provider entitlement, media quality,
  latency, prices and successful billable generation remain unverified.
- A model name alone is not a protocol. Official multipart OpenAI video,
  custom signatures, callback-only APIs and other unsupported contracts need
  separate adapters/acceptance; do not claim universal domestic-model support.
- Existing baseline `TestPelicanGroupRouterRoutesThroughTheOpenAIScheduler`
  intermittency was reproduced without these changes. No full-suite pass is
  claimed. Existing translation-fixture/Browserslist/bundle-size warnings remain.
- Backup S3 guards also block edits when video and backup storage are separate;
  review this conservative operational restriction before production rollout.
- Synthetic fixtures are memory-backed: do not recreate the fixture container
  while simulated jobs are pending. Restart only the app for recovery checks.
- No commit, GitHub push or production release was performed in this task.

Reproduction commands are in [SUB_MS_BUILD.md](SUB_MS_BUILD.md); protocol setup
and restrictions are in [VIDEO_PROVIDER_TEMPLATES.md](VIDEO_PROVIDER_TEMPLATES.md).
