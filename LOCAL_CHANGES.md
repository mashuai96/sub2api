# sub_ms Behavior and Verification

## Local only: customer workspace, 2026-12-04

Visual follow-up: customer sidebar sections, all six primary links, original
icons, balance area, header and connection center now follow the approved HTML.
Additional account routes are available from the personal-workspace button.
Sidebar geometry was compared against the original at 1440x1050; API state and
unknown completion rates stay factual. Follow-up regression: 55 passed; build,
typecheck and lint passed. Latest browser evidence and limits are documented in
../ops/reports/subms-workspace-upgrade-20261204/html-alignment/REPORT.md.

Implemented the approved six-page design in the Vue application: overview,
connection center, model cards/comparison, usage details, Responses playground
and image MCP. Full pricing, charts and existing account functions remain
accessible. New styles apply to the customer console; administrator and observer
navigation retain their original scope.

Image MCP at POST /api/mcp/image dispatches fixed routes through the existing
gateway, preserving API-key authentication, permissions, billing and ownership.
No second wallet or task store, automatic replay or client key persistence was
added. Image catalog and async storage retain their existing configuration gates.

Final focused frontend regression: 95 passed. Initial full frontend: 7,208
passed, 5 failed, 53 skipped across 683 files, with four failed files. All affected
areas were fixed and passed the focused rerun; the full suite was not rerun.
Image MCP race tests, relevant backend tests, type checking and build passed.
Browser fixtures passed 36 responsive layouts and seven interaction groups with
zero external requests. Final mobile chart refinement was rebuilt and verified.

UNPUBLISHED. Baseline: complete published 2.27.0-riyue-ms.63; application version
was not advanced. No server, database, WAF, route or live inference was changed.
Built frontend preview: http://127.0.0.1:18914/dashboard, with isolated fixtures.
Build: .build/workspace-ui-20261204/dist. Evidence and source delta:
../ops/reports/subms-workspace-upgrade-20261204/REPORT.md.

## New165/9010 upstream 2.27.0 ms.63, 2026-12-04 11:48 Beijing

Official stable v2.27.0 / e51db71ff7dceea1b343ad39bf48e84c0fb1ce95 merged onto
complete published ms.62. Final revision a34ec94310347dbeaf92a43272bbab315f29e2ee.
Preserve strict browser ingress, genuine call identity, cache/image settlement,
execution-unknown replay vetoes, v1 startup budget, long-media exceptions and
custom usage/video views. New generic reset retry cannot override those vetoes.
52,643 backend, 7,274 race, 486 PG/Redis, 327 real-Redis recovery and 7,195 frontend
tests passed; skipped tests are reported separately. Built UI and actual-image
new/old compatibility, wallet/cache, deadlines and 8-second drain passed.
Add only 404_ai_ops_emergency.sql; 514 old migration checksums remain, now 515.
New emergency policy remains empty. 9010 reader/background-disabled role, local
DB/Redis TLS, data, pool and 90/120-second drain preserved. Only 9010 app replaced;
9009 remains the traffic destination. No WAF change or paid production inference.
An external Baota .well-known configuration update after deployment was isolated
and retained; business routes were unchanged. Existing go-redis maintenance
notification warning is recorded, not claimed fixed. 346 files safely synced.
Task scratch/build caches cleaned; source, program, compressed tests, images and
verified backups retained. See ../ops/reports/subms-upgrade-9010-20261204/REPORT.md.

## New165/9009 upstream 2.26.1 ms.62, 2026-12-02 08:50 Beijing

Official stable v2.26.1 (33ccaf48cba0105de45db42999ed644d2959bd01) merged onto
complete published ms.61. Final revision 2d3bce8c1abb2a72c76077d49f53d9902bf30d24.
Preserve published customizations, strict browser_tabs normalization, image-cache
unknown-intersection settlement, v1 deadline/retry vetoes and long-media budgets.
Native standalone context retains upstream identity. Browser normalization follows
original ingress/session capture; handler handshake regression preserves its veto.
297 files synced; pristine BlacklistDialog replaced by upstream IPRuleDialog.
52,198 unique backend tests covered by the initial full run plus final two-file
regression and three serial health-package repetitions; preserve the initial timing
failure and exact evidence. Final 5,284 focused/5,284 race, 449 PG/Redis, vet,
7,160 unchanged-frontend tests, built UI and real-image billing/rollback/media pass.
514 migrations unchanged; 9009 writer, DB/Redis TLS, 128/8 pool, data and 90/120
second drain retained. Only image and exact 29008 ACX origin allowlist changed.
9010/ms.61 remains untouched; no traffic/WAF/route switch. Old peers do not enforce
new DeepSeek quotas or whitelist_rules. ACX29008 still.62, so v1 is Sub-local only.
Own scratch/compiler files/native copy and unused builder caches cleaned; complete
source/binary, compressed logs, current/rollback images and verified backups kept.
See ../ops/reports/subms-upgrade2261-9009-20261202/REPORT.md.


## New165/9010 integrated ms.61, 2026-12-02 00:16 Beijing

Published 2.26.0-riyue-ms.61 from complete ms.60; revision
8a1c9bf7275d8077cf0913a9b1f38a73fb53bbfa. Strict ambient browser_tabs accepts
absent/null/empty namespace without weakening genuine tool call ownership.
Unknown image/cache intersection stays explicit; valid aggregate billing works
without inventing image-cache counters or changing prices. Recovery v1 only
constrains existing retries and targets an exact ACX origin. Uncertain submitted
POSTs stop; preserve precise HTTP/2/ticket/local rejection diagnoses. Long image
requests retain existing budgets, with no new text 60-second deadline. Add
write/flush/ingress-cancel evidence and separate tool/reasoning/text timing.
50,869 backend, 3,300 focused, 3,300 race, 433 PG/Redis, vet and actual-image
wallet/media/long-stream/rollback checks passed. All 295 frontend assets retained;
514 migration checksums unchanged. 9010 reader, local DB/Redis TLS and data remain.
Only image, 90-second app drain, zero delay and exact 29008 allowlist changed;
container stop 120 seconds retained. No route switch or paid production test.
29008 is still ACX .62: only Sub's local deadline is active pending peer upgrade.
53 source files synced; task scratch/cache cleaned with useful source, binary,
compressed evidence and rollback kept. See
../ops/reports/subms-ms61-integrated-9010-20261201/REPORT.md.


## New165/9009 ms.60, 2026-12-01 21:18 Beijing

Published 2.26.0-riyue-ms.60 from the complete ms.59, retaining the ms.57 peer lineage.
Revision 0df03ac7198b3c7a26986ab5b8708e2f80cfc24f. Exact upstream cooldown codes
retain 400, bounded Retry-After and no automatic replay or whole-channel penalty.
New policy_cooldown logs distinguish existing restrictions from fresh cyber hits.
Account UI labels today's errors and process-local HTTP errors separately, adds
deduplicated persisted Responses final outcomes including HTTP-200 stream failures.
Cancellation/incomplete/unknown observations stay separate; v2 display cache keeps
mixed-slot compatibility and existing monitor pause thresholds remain unchanged.
9009 application drain explicitly 90 seconds within the existing 120-second stop
budget; log active handlers and completion. 50,841 backend, 7,105 frontend, 433
PG/Redis, 309 race tests and actual-image 8-second stream drain/rollback passed.
514 migrations unchanged; 9010/ms.59, traffic routes, WAF and other apps retained.
27 files synced; source/binary/rollback/evidence retained, task scratch/cache cleaned.
Four frontend compiler scratch files (126,153 bytes) remain after automatic policy
blocked deletion. Independent scheduled backup has pre-existing failures; no backup
configuration changed and full rollback backup hashes reverified. Details:
../ops/reports/subms-ms60-9009-20261201/REPORT.md.

## New165/9010 ms.59, 2026-12-01 18:25 Beijing

Published 2.26.0-riyue-ms.59 from complete ms.58, reconciling the ms.57 peer.
Revision b7039a5e2bc4ccb5d651422b5b373ea17819c458.
Recognize verified agent.browser_tabs ambient UI context and allow verified
automation/heartbeat envelopes alongside unambiguous historical tool records.
Preserve unknown/genuine missing tool identity and response-owner rejection.
Expose structured upstream_bad_request and continuation_context_unavailable as
400/409 instead of generic 500, without replay or account-health penalties.
Parse explicitly reported cached image-input tokens; preserve existing prices,
Fast and cache-subtraction rules, and never infer missing image-cache counts.
Bounded diagnostics prefer late invalid items and include numeric usage and
request attribution for billing failures. No raw prompt or credential logging.
50,827 backend tests and 1,069 focused tests passed; old/new real-image replay,
error, exact image-cache settlement and old-version compatibility passed.
Only 9010 replaced; 514 migration checksums, mounts, TLS and reader roles retained.
Old process exited normally but exhausted its existing 5-second drain budget.
9009, routes, WAF and other services retained. No paid inference or Git commit.
Detailed audit and limitations: ../ops/reports/subms-ms59-9010-20261201/REPORT.md.

## New165/9010 ms.58, 2026-12-01 17:02 Beijing

Published `2.26.0-riyue-ms.58` from complete ms.57 after reconciling the live
ms.55 and ms.57 source manifests. Revision `14b19c1591bf622042bc5f81850ef05fd81a1041`.
Completed replayed web-search items have their own item ID. They no longer
block conversion of verified Codex delegation envelopes to user input.
Both local missing-`call_id` error variants were reproduced with the exact
older images; the new image passes both replay forms and still rejects
unpaired genuine results and unowned previous responses. 50,811 backend checks,
314 targeted checks, and isolated mixed-version rollback and reader UI passed.
Production 9010 health, TLS, mounts and reader roles verified; 514 migrations and
all other services and routes retained. No domain switch or paid inference.
See `../ops/reports/subms-ms58-9010-20261201/REPORT.md`.

## New165/9009 ms.57, 2026-12-01 15:56 Beijing

Published `2.26.0-riyue-ms.57`, based on the complete publishedms.56, with the
reviewed previously unpublished ACX error adapter. Upstream latest rechecked at
15:50 remainsv2.26.0/7282d9c4a787e2932208569f289c537404122e61.
Source8308da0526b384951fbf1d59923fff7bc2a494e2; image9154ab23bdba95ae5c63c8b285dcd69068ecd6d341a9aa7943c95be008a75f51.
Structured errors no longer collapse to generic500solely because health policy
uses[100]. Bound RPM,risk outage and exhausted retry budgets stop replay; memory
retry remains at most one and configured zero stays zero. No whole-channel health
penalty for request-scoped failures. Committed streams terminate once and preserve
known usage without changing billing/Fast/cache rules or bypassing authorization.
50807backend/1603race/446PGRedis/7098frontend passed; actual-image3protocols,
cache-wire parity,new/old/new billing compatibility and12UIviews passed. Earlier
candidate failures were fixed,not waived; final whole suite has zero failures.
No schema change,514applied checksums preserved. Only9009image changed; localTLS,
PG128/8,Redis256,writer/V2/trusted proxies retained.9010,ACX,40000androutes unchanged.
All20changed source paths synchronized,unrelated work and original copies retained.
Cleanup completed with exact lists; current/previous images and two verified full
backups retained. The16:00core backup completed16:10:08and includes the new runtime
plus158core tables(4706302data bytes); no extra restore drill or backup policy
change. No domain cutover,paid inference,Gitcommit orpush.
See `../ops/reports/subms-ms57-9009-20261201/REPORT.md`.

## New165/9009 ms.56, 2026-11-30 16:04 Beijing

Published `2.26.0-riyue-ms.56` from complete published ms.55 plus official
v2.26.0 `7282d9c4a787e2932208569f289c537404122e61`. Source revision
`81741a7dc4fb5bb0daddb37d816992c8655bfc25`;427release changes synchronized
without overwriting unrelated unpublished work. Cache wire/settlement parity,
Fast costs, video, timing diagnostics, authority and financial semantics retained.
Known mixed automation/delegation bootstrap400fixed; malformed IDs remain
rejected, guidance corrected and bounded content-free structural diagnostics
added. The six historical errors still lack offending input structure, so this
is not claimed as their proven unique cause. No synthetic IDs/history omission.
50723backend/460race/341focused/446PGRedis/7098frontend tests passed, plus
actual-image parity/rollback and12UIchecks. Two full383table restore checks.
9009writer/V2on/pool128/8/localPGRedisTLS retained;9010,ACXandroutes unchanged.
Only additive249/403migrations,512previouschecksums unchanged;398/399/400deferred.
V2naturallyadvanced16:04->16:14;finalbillingpending0. Scopedcleanupcomplete.
Essentialdatabasebackupplan andsyntheticreplicationtested, but productionstandby
NOT installed: wal_level=logical requires separately confirmed primaryrestart.
See `../ops/reports/subms-ms56-9009-20261130/REPORT.md`. NoGitcommit/push.

## New165/9010 ms.55, 2026-11-29 00:09 Beijing

Published2.25.6-riyue-ms.55 from the complete publishedms.54 and officialv2.25.6
82988694ae4cece6493562cd06bc323c8b290b14. Release source
8fe0b7dff5f0faedf93259c7bcda1b5daef82837; binary
ecdbab0b4eff427910014a5108c100dde8a460b6cbef0810b4736e1c2b124fbe.
Downstream HTTP/WS usage now projects the same customer cache classification
and deterministic sample as settlement. Recompute totals without counting
cached input twice; retain original measurements for account cost and audit.
Latest FreeFast statistics/group constraints merged without retiring diagnostic
tables/UI, original controls or staged accounting.401/402additive migrations
applied,510previous checksums kept,398/399/400still deferred.
9010 retains local PG/Redis TLS,128/8,reader/global jobs off/V2off and its existing
data volume. Trusted proxies now include loopback.9009 and routes unchanged;
user must switch traffic for new requests to use the fix.
Full49618/race405/integration422/focused91 and actual-image parity/rollback/12UI
checks passed; final test-only lock-copy repair rechecked389routes and vet.
165changed source paths merged into the working tree preserving unrelated
unpublished edits, which were NOT packaged. No Git commit/push.
Two PG backups independently restored; task-owned build scratch cleaned.
Full receipts:../ops/reports/subms-ms55-9010-20261128/REPORT.md.

## ACX Risk-Unavailable Contract, 2026-11-28 (Local Only)

Extend the existing unpublished ACX error contract for the exact structured
`risk_control_unavailable` code. Preserve503/retry-later instead of generic502,
stop same-channel/next-account replay and suppress request-scoped account-health
penalties. Cover direct HTTP, compatibility HTTP, SSE and buffered-SSE-to-JSON;
"no violation" must not be mistaken for a policy keyword. Actual403 policy and
unconfigured/unavailable reviewer semantics remain unchanged.

206service and270handler test/subtest passes,12conditional skips; no live port,
DB/Redis/TLS, trusted proxies, Fast/billing, role or account changes. The current
ms.54 source manifest has no missing paths. No deployment and no chat messaging.
Full report and coordinated ACX/companion changes:
`../ops/reports/risk-admission-local-20261128/REPORT.md`.

## ACX Error Contract Adapter, 2026-11-27 (Local Only)

Add explicit handling for ACX's header-budget exhaustion, bound-account/pool
RPM and request-memory-capacity errors. Prevent request-scoped errors from
disabling an entire upstream channel before retry classification. Stop automatic
replay when ACX's budget is exhausted or bound history cannot move; memory
capacity gets at most one retry, while configured zero still stays zero.
Preserve client429/503/504 in JSON and committed SSE. No keyword-only matches,
policy bypass, history omission, billing/migration change or deployment.
Local service/handler regressions and the ACX companion-side changes are recorded
in `../ops/reports/acx-error-fixes-local-20261127/REPORT.md`. Existing work is
preserved; no other chat was contacted. Both candidates remain unpublished.

## New165/9009 ms.54 Image Promotion, 2026-11-27 21:23 Beijing

Reused the exact current9010 image without rebuilding. Only9009's Compose image
and `SERVER_TRUSTED_PROXIES=172.30.165.1/32,127.0.0.1/32` changed. Existing writer,
V2/background jobs, local PG/Redis TLS, pool128/8, volumes and bindings retained.
The fullms.54 source/compatibility overlays below are unchanged;510 migration
entries unchanged.9010 and every other container/route remained untouched.
Two synthetic proxy-chain login requests changed from shared429 to missing-field
400 with independent Redis counters while the original localhost ban persisted.
No real credentials/inference. Health/UI/private origin/TLS/scheduling verified.
Traffic remains user's choice; public9010 still has its original trust settings.
Oldms.53 rollback image/config retained;unused builder cache174.4MB reclaimed.
Report:`../ops/reports/subms-ms54-9009-login-proxy-20261127/REPORT.md`.

## New165/9010 ms.54, 2026-11-27 17:29 Beijing

Published `2.25.4-riyue-ms.54`, final source
`1be4c3cb05809a19288d3de79c28afcf4be4a85a`, from the complete publishedms.53.
Official v2.25.4 commit `d8f00260f44bf6a6d0385eaa92c74841ab5476d5` was verified.
Retained diagnostics and staged billing/cache invalidation for the ms.53 peer;
destructive migrations398/399/400 stay deferred without ledger/checksum edits.
Pure request hashes/validation are reused; no permission TTL or final authority
check was relaxed. Full frontend visibility is independent of periodic jobs.
9009 remains unchanged,9010 uses existing local Sub PG/Redis with verified TLS,
pool128/8,reader snapshots and V2 disabled. No domain cutover or paid inference.
All19 changed files match the tested frozen source; unrelated work is preserved.
No Git commit/push. Final Compose is
`/opt/sub-ms-9010-ms54-20261127/ui-fix/compose.json`, not the retired directory.
Paired preparation latency is roughly unchanged to modestly faster; allocation
bytes fall11%-15%, not a promise to eliminate upstream/risk-service long tails.
Health/UI/admin/private-WAF/scheduling/TLS, shared billing/rollback and cleanup
receipts: `../ops/SUB_MS_2254_MS54_9010_165_20261127.md`.

## Retired165/9008 And9010, 2026-11-27 09:55 Beijing

Latest direct user authorization deleted both named application containers and
the exclusive9010/ms.52 image/tags. Preflight found no in-flight HTTP connections
or proxy/startup references; both exited normally. Configurations and compressed
logs were privately archived before removal; Compose files renamed retired.
9008 shared ms.53 with active9009, so that image remains. Previous ms.51 remains.
9009 container`0d3c39ea1b00`,image,start/config,PG/Redis,ACX,WAF,routes and formal
SSH tunnel are unchanged;9009 health/ready/public settings200. No DB,Redis,data
volume,source or business-record deletion. No broad prune,build or Git commit.
Historical9008/9010 deployment records below are not current operating state.
Do not rerun the retired deployment/audit scripts that require those containers.
Report:`../ops/reports/subms-retire-9008-9010-20261127/REPORT.md`.

## Repaired9009 Scheduler Publication And Compared Slots, 2026-11-27

At09:10 Beijing, changed ONLY9009 snapshot mode reader -> writer and gracefully
recreated it from the same ms.53 image. An empty new Redis had no publisher;
ready200/unauthorized401 had missed actual generation503. Snapshot publication
now comes from9009's own database; no old data or cache was copied/restored.
Standby=false,V2 enabled,pool128/8,TLS and private bindings retained.
Current container:`80ba7dac0d51ea7121a4fc907a3486146aa31f61e003598e576ab40524c78ddc`.

Both9008/9009 completed4/4 bounded real requests with the same model/effort/input.
Excluding one warmup each, first-visible medians3.675s/1.667s and pre-send
2.219s/11.6ms. Five-minute PG/Redis/ready checks21/21 each; no endurance/high-load
claim. Different data domains, live loads and caches prevent attributing all
differences to SSH. Old shared scheduler outbox also has a backlog; not modified.
9008/9010,formal tunnel,other containers/routes preserved; Channel Manager paused.
No application code/image build or Git commit. Config backup and evidence retained.
See`../ops/reports/subms-9008-vs-9009-20261127/REPORT.md`.

## Deployed Existing ms.53 To165/9008 With Direct SSH, 2026-11-27

At08:40 deployed the same validated ms.53 image to new private9008; no rebuild
or application source change. It shares9010's old database via the formal165
direct SSH tunnel and original TLS Redis,not9009's local data domain. Keep full
UI/API role,unique node ID,pool128/8 and verify-full; no domain switch.
At08:43 user requested V2 summaries: enabled only9008's worker,observed real
watermark advancement08:07 ->08:43,300s cadence. No manual historical backfill.
9009/9010,tunnel,other services/routes unchanged; Channel Manager remains paused.
Scope tests,health/private origins,application tunnel sockets,TLS and510 migration
checksums passed. Cleanup completed;0B unused build cache,no business deletion.
See`../ops/SUB_MS_9008_DIRECT_SSH_20261127.md`. No Git commit/push.

## Activated: ms.53, 165/9009, 2026-11-27 08:25 Beijing

Data owner activated the same verified ms.53 image at08:25:12, after the user
explicitly accepted leaving post08:08:50 snapshot records uncopied. Standby is
false; new-database V2 is enabled. Ready/public settings200,unauthorized APIs401,
private origins and new PostgreSQL TLS connections verified in the activation
receipt. Current container:`20c3991f8bd62af23433e37ae4a6c9bb69275bfec6be6ae8d13e7e9576fc6778`.

The new database is now authoritative for9009: no further catchup,old-snapshot
restore or overwrite is permitted. Do not reapply the old standby-only plan.
9010/old database/domain routes remain unchanged; Channel Manager stays paused.
User controls traffic switching. This follow-up only reviewed the local receipt
and updated records; no code rebuild or production operation was performed.
Evidence:`../ops/reports/sub-data-local-20261127/activate-target.json`.

## Released In Migration Standby: ms.53, 165/9009, 2026-11-27

At08:12 Beijing deployed `2.25.3-riyue-ms.53` from complete ms.52. Auth cache-miss
reads become one consistent SQL projection; existing cache/final-send/financial
semantics remain. Selection IO covers sticky paths. No schema or upstream merge.
`RUNTIME_MIGRATION_STANDBY=true` precedes setup/dependency construction: no data
connections or business workers; health/static200,ready/API503. New local PG/
Redis/TLS parameters are staged; business is NOT active.9010/routes unchanged.
User separately paused Channel Manager at08:13; data/config retained,autostart off.

Combined backend49,390,race4,652,integration399,vet,actual-image billing/Fast/
rollback and12 page checks passed. Exact source provenance/late gates documented;
production TTFT not measured.14 reviewed deltas synchronized without overwriting
unrelated work. Source`0be744690b4b8b08f6034aab2508a0791adecaad`; no Git commit/push.
Scoped build cleanup completed. This standby phase was superseded by the
08:25 activation described above; do not restore its old runtime configuration.
See`../ops/SUB_MS_AUTH_STANDBY_9009_165_20261127.md`.

## Released: Send-Path Authority Reads, 165/9010, 2026-11-27

At00:54 Beijing, released `2.25.3-riyue-ms.52` only to new165/9010 from the
complete published ms.51 baseline. Single-snapshot account/parent/group/pause
projection, combined slot authority and final managed-grant fencing reduce
roundtrips without extending auth/admission TTLs or removing final checks.
Bounded SQL/Redis observations preserve first-visible timing and colors.

The user's larger-pool request is applied as128 max-open/8 idle. Database uses
the existing formal SSH tunnel at `db-direct.riyuexy.internal:15432`, verify-full
TLS preserved. Ten tunnel sockets, no public5432 socket, and both private origin
bindings verified. Redis/node/role/work settings unchanged; V2 aggregation stays
only on9009. No9009/ACX/CC/tunnel restart, proxy switch or new database migration.

Combined backend49,376, race6,372, database integration108, vet, frontend build,
actual-image shared billing/cache/Fast/rollback and12 browser views passed.
Injected20/40ms DB RTT benchmarks improved pre-send median2.223->1.632s and
4.103->2.778s, but did NOT reach the <=1s median/<=1.5s P95 target. No production
inference test or upstream-tail fix is claimed. See the report's exact measured
revision and final managed-fence-only patch distinction.

Source `5b4528148d2755a42268d5ee8bfea7d2c9d4a029`. Server builder cache and
reviewed local scratch cleaned; source/current/rollback/backup evidence retained.
26 reviewed source deltas synchronized without resetting existing work. No commit
or push. Details: `../ops/SUB_MS_PRESEND_9010_165_20261127.md`.

## Configured: 9009 Direct DB Tunnel And V2 Handoff, 2026-11-26

At 22:24 Beijing, only new165/9009 was recreated with the same ms.51 image.
Its database connections now use the persistent, restricted direct SSH tunnel:
`db-direct.riyuexy.internal:15432`, mapped to host bridge `172.30.165.1`.
The existing database certificate covers that name, so verify-full remains.
128/8 pool limits, connection/cancellation protection, app ports and Redis remain.
The dedicated systemd tunnel starts at boot and passed automatic recovery,
authenticated read-only TLS, prohibited-destination/command/reverse-forward tests.
9010, other application containers and public proxy routes were not changed.

Enabled only the V2 passive aggregator on9009. Shared configuration was already
enabled; the old238 workers stopped at10:30 while new replicas had disabled this
worker. Stats had therefore stopped at10:28. The same published RecomputeRange
implementation backfilled10:28 to22:26 in72 bounded ten-minute chunks, finishing
22:34, under the existing singleton lock. No balances, raw usage, billing queues,
dedup records or payment data were rewritten; active intelligence probes unchanged.
Both slots' monitor APIs return populated shared data. No app source/image rebuild,
new migration, paid inference, Git commit/push or automatic public cutover.
Evidence and rollback: `../ops/SUB_MS_9009_DB_TUNNEL_V2_20261126.md`.

## Released: Upstream 2.25.3 And 9009 Pool 128, 2026-11-26

At 21:38 Beijing, upgraded only new 165/9009 to `2.25.3-riyue-ms.51`,
from the complete published ms.50 source plus upstream v2.25.3. Published
customizations and the bounded lib/pq connection/cancellation patch remain.
The only runtime configuration change is max-open connections 32 to 128;
idle cap 8, lifetime 30 minutes, idle lifetime 5 minutes, certificate verification,
database/Redis endpoints and the five-second connection timeout are unchanged.
9010 remains ms.50 / pool 32; other containers, routes and public traffic were
not changed. Both loopback and `172.17.0.1:9009` remain available.

Full backend/frontend/race/vet, real-image billing/audit/shared-cache tests,
full production-backup restore, old-peer and new/old/new compatibility passed.
Eight exact upstream migrations were applied; the ledger now contains 510.
Two destructive upstream migrations are deliberately deferred for old-9010
compatibility, without false completion records. No historical billing replay
or deletion was manually performed on production. One already-staged event
completed naturally only in the isolated restore, with matching debit/usage.

Frozen source `1b5051ce27dd6630e3e083a1203d0b532ac92447`; source archive,
runtime, verified backup and rollback image/configuration are retained.
The local source delta is synchronized without resetting unpublished edits;
the local lib/pq replace comment/location is preserved. No Git commit/push.
Increasing the connection limit does not repair the underlying network loss.
See `../ops/SUB_MS_2253_9009_165_RELEASE_20261126.md` for evidence and cleanup.

## Requested 9009 Private Origin Binding, 2026-11-26

At 17:30 Beijing, added `172.17.0.1:9009` alongside the existing loopback binding
on 165 after verifying the 9009 application had no established HTTP connections.
Only 9009 was recreated; it remains ms.49 with the same environment and data
mounts. SafeLine tengine/management probes passed; public-IP 9009 stayed closed.
The active 9010 container, all other services and reverse-proxy routes were
preserved. No image upgrade, site save, database/Redis change or build occurred.
The private Compose backup and operation receipts are retained in
`../ops/DB_GUARD_165_9010_20261126.md`.

## SafeLine Private Origin Binding, 2026-11-26

At 17:21 Beijing, the 165/9010 ms.50 standby gained `172.17.0.1:9010` alongside
its existing loopback binding because SafeLine rejected a loopback origin.
Only 9010 was recreated, after confirming no active clients; image, environment
and data mounts were preserved. SafeLine tengine and management namespace
readiness probes returned 200; public-IP 9010 remained closed. 9009, other
containers and reverse-proxy routes were unchanged. The user manages the site
save/cutover. Private Compose rollback evidence is retained; no build garbage
was produced. See `../ops/DB_GUARD_165_9010_20261126.md`.

## Released: Bounded DB Connections And Cancellation, 2026-11-26

At 16:48:45 Beijing, published `2.24.1-riyue-ms.50` only to the new 165/9010
standby. Complete ms.49 source and existing customizations remain, with a local
lib/pq v1.10.9 patch for five-second initialization and two-second cancellation
cleanup. Context cancellation covers SSL/auth, BEGIN and COPY; lazy SQL Open,
error contracts and safe connection reuse are retained. No short blanket SQL
timeout or monetary replay was introduced.

Full backend 48,551, race 2,642, billing integration 64, driver/TLS fault tests,
actual-image pricing/audit, shared SQL/Redis, rollback and 12 browser views passed.
Live readiness, 289 assets and invalid-credential large request passed; migration
ledger 502 remained identical. 9009, existing routes, DB/Redis and other services
were preserved. The return-path packet-loss issue is confirmed but NOT repaired;
healthy standby checks do not prove production traffic recovery. No cutover.

Source `a5351095e2ed03ddc9d3385349d8f861d24a6909`; cleanup and preserved artifacts
are recorded in `../ops/DB_GUARD_165_9010_20261126.md`. This outcome note was added
after packaging; the frozen source manifest remains unchanged.

## Deployed Existing Release To New Host, 2026-11-26

Deployed the complete published ms.49 image to 38.46.219.165, container
`sub-ms-9009`, bound to `127.0.0.1:9009`. The user manages public reverse proxy.
Existing PostgreSQL, Redis DB0, secrets and business configuration remain shared;
no code merge, new database, data restore or domain switch occurred. Source
9009/ms.49 and 9010/ms.48 remain unchanged. Full UI and 290 assets verified;
admin/auth, TLS data connections and upstream transport checks passed.
The new full node reads existing scheduler snapshots and disables selected
local cleanup/aggregation workers. Legacy internal upstreams use restricted
SSH links to the old host. Do not retire the old writer/upstreams yet.
Only scoped DB/ACX source allowlists and SSH link access were added. Unrelated
concurrent ACX deployment was preserved. No paid generation was tested.
See `../ops/SUB_MS_NEW165_DEPLOYMENT_20261126.md` for evidence and cleanup.

## Released: Request Preparation Optimization, 2026-11-22

Released ms.49 from the complete published ms.48 source to 238/9009 only at
17:35:46 Beijing. 9010 and public routes remain unchanged.
Request-local pure computation caching and exact-body independent readers
reduce repeated history decoding, canonicalization and body copying. Mutable
account/owner/tool authorization is still checked on every actual attempt.
Reasoning projection preserves complete input and numeric precision; additional
timings and payload-category byte counts contain no customer content.
Includes the separately reviewed structured model-404 and error request-ID
repairs. No schema, billing, audit, model, proxy or public-route changes.
VM2 stays removed. Final source is `460113d0fab96c16199382e121bbd983dc0dc3b8`.
The 65MiB synthetic preparation median improved 44.82-46.76%; cumulative
allocation fell 79.99-82.48%. Production TTFT improvement remains unverified.
Full backend 48541, final handler 4526/service 8, race 1816, frontend 6835,
actual-image billing/history/audit, 12 browser views and full restore/rollback
passed. Both slots remain healthy. Cleanup preserved current/rollback images,
two verified backups and rebuilding artifacts. No paid inference or Git push.
Source and final gates are recorded in `.build/preforward-ms49-9009-20261122`;
see `../ops/SUB_MS_PREFORWARD_9009_20261122.md` for measurements and cleanup limits.
This outcome note was amended after packaging; the frozen source is unchanged.


## Released: Upstream 2.24.1 To 9010, 2026-11-22

At 10:00:18 Beijing, 238/9010 was upgraded to `2.24.1-riyue-ms.48` from the
complete published ms.47 baseline. Cache-read billing and customer whitelist,
raw account costs, free Fast, video, usage UI, channel manager and original
audits remain. VM2 and the retired layered integration stay removed. This
supersedes the earlier official-only 9010 preparation; that image was not deployed.

Source `4ffe3fecaa7324a7e79362a8b24f830f18f029f6` includes upstream v2.24.1 and
preserves 8,880 published files byte-for-byte. Custom cache billing and official
procurement snapshots coexist in 70-column inserts. The upstream probe receipt
now survives the request-local usage copy while keeping raw account costs and
canonical settlement intact. Existing configuration was not reset.

Full backend48,525/1,112 conditional skips, frontend6,835/53, focused race1,158,
15 release guards, build/vet, actual-image mock billing/audit/94MiB requests,
shared-Redis writer-order checks,12 browser views and full backup restore with
both old9010 rollback and9009 coexistence passed. Final race uses a documented
UTC test-only overlay for the pre-existing global timezone initializer; runtime
source is unchanged by that fixture. Failed initial receipts remain recorded.

Only9010 was replaced.9009/ms.47, its source, all other41 containers, public
routes, shared SQL/Redis credentials and data mounts remain unchanged. New
scheduler features stay off while the peer is older; enabling probe penalties,
Qwen video modes or independent OAuth429 requires a compatible-peer plan.
Migration ledger502 preserves497 historical entries;290 asset hashes verified.
At10:04 both health endpoints were OK, with no VM2-unavailable/critical SQL/panic
signals. No paid generation, public cutover or Git commit/push was performed.

Task-owned clone/build scratch and unused builder cache were cleaned; current
and rollback images, verified full backups, frozen source and receipts remain.
See `ops/SUB_MS_UPSTREAM_2241_9010_RELEASE_20261122.md` for hashes, disk deltas,
test limitations and recovery. Main source was synced without resetting the tree.

## Released: Remove VM2 From 9009, 2026-11-21

At 22:44:08 Beijing, 238/9009 was released as `2.23.1-riyue-ms.47`, starting
from the complete published ms.46 source. It removes
the VM2 engine, vendored rules, bridge client, admin pages/routes, dispatch hooks
and remaining retired layered-engine code. Original content moderation, prompt
audit, penalties, safety prompts, allowlists and evidence remain governed by
their original settings. Disabled upstream auditing no longer retains a second
copy of a potentially large request. No schema or financial data changes.

Source revision: `5bff490707bdfb00fceeb8dabd7c18e51d6f24d0`. The 9010 runtime,
its referenced companion, shared risk settings and domain routes remain unchanged.
The new 9009 binary does not read VM2 settings, and its VM2 environment is removed.
Original audit APIs remain200/authenticated; retired VM2/layered APIs return404.

Backend6231, race6231, frontend6747, all-package compilation/vet, 12 release
guards, synthetic actual-image JSON/SSE/94MiB request and original moderation
block/evidence checks passed. New/old/new rollback and 12 browser views passed.
Final race cases are serialized because existing tests concurrently change Gin
test globals; request goroutines remain instrumented. No paid inference.
Production289 asset hashes and497 unchanged migration rows were verified.
At22:47:47 both slots remained healthy, with no VM2 unavailable errors in the
bounded post-release log and successful follow-up manager polling.
Cleanup recovered1,505,792,000 server bytes and2,190,794,752 local bytes; current
and rollback images, verified backups and rebuild source remain. No Git commit,
push or domain cutover. See `ops/SUB_MS_VM2_REMOVAL_9009_20261121.md`.

## Released: Upstream 2.23.1 To 9009, 2026-11-20

At 23:55:13 Beijing, 238/9009 was upgraded to `2.23.1-riyue-ms.46` from the
complete published ms.45 baseline. All published custom billing, usage, video,
VM2 and channel-manager features are retained. The structured ACX risk403 fix
below is included. Native Videos dispatch now respects requested models and
existing custom adapters in mixed groups, preserving JSON/multipart bodies.

Final source revision: `bfa0dfe788802640a856c7ca20a77dc01486502a`.
Controlled main-site writes are enabled on 9009. The independent manager's
control.3 client targets 9009 explicitly, with no fallback. Both slots still
share account records. 9010 runtime/Compose, its VM2, public routes and selected
risk policy remain unchanged since the user's restriction; an earlier same-image
9010 recreation before that restriction is recorded, not concealed.

Full backup restore and new/old/peer rollback passed. Final race841, focused
video625, frontend6766/53 skips, ten release guards, actual-image compatibility,
desktop/mobile and291 production asset checks passed. The initial backend run's
single timing-sensitive keepalive failure passed20 unchanged reruns; exact scope
and limitations are in `ops/SUB_MS_UPSTREAM_2231_9009_RELEASE_20261120.md`.
No paid inference, Git commit/push or domain traffic switch.

## Local: Preserve Relay Risk 403, 2026-11-19

Read-only production diagnostics confirmed that ACX `policy_blocked` and
`risk_review_unavailable` HTTP 403 responses were retried and eventually mapped
to generic HTTP 502 by 9010. These exact structured errors now terminate native,
passthrough and compatible OpenAI HTTP requests without retries, account-health
penalties or new local cyber-policy violations. Safe code/type/message and
non-retryable intent are retained; private rule details and echoed input are not.
Already committed SSE responses carry a terminal error and intended status 403.
Unknown 403 and genuine credential failures retain their existing behavior.

Network-isolated regression: 140 passed, zero failed/skipped. The original
code reproduced four incorrect retry decisions; mock forward calls now make
one upstream attempt and return 403. Task-owned build caches were removed.
This is not a deployment or a change to VM2 selection, ACX policy, production
credentials, rules or routing. No paid inference or Git commit/push.
See workspace `ops/SUB_MS_UPSTREAM_RISK_403_20261119.md` for evidence and checks.

## Released: Upstream 2.23.0 And Native VM2, 2026-11-19

At 16:29:14 Beijing, released `2.23.0-riyue-ms.45` to 238/9010 only.
The upstream `v2.23.0` three-way merge preserves custom usage/Fast/cache billing,
video and channel-manager changes, including the previously unpublished work.
Source revision `2bb2396614d6e7bd87329fa37eacb8c073b96362` is captured in the
immutable release manifest. No Git commit/push; 9009 and domain routing unchanged.

The native VM2 engine/rules remain pinned to `8fdefdae9fe73d5027142c186ca707a61c4c2859`.
Original auditing stays selected and Jev stays off. The administrator can select
15 existing platform types with all/invert/clear controls. Excluded platforms and
unsupported protocols retain original auditing; selected VM2 outages fail closed.
GPT inspection and current-session-only sanctions are explicit adaptations.
Old custom layered/extraction routes are disconnected, and their owned production
history, policies, pins/sanctions and Redis state have now been removed after
fresh scoped backup/recovery. Original audits and business/financial data remain.
Empty compatibility schemas plus a new `off` tombstone protect old-9009 behavior.

Final r4 checks: backend46086 passed/1016 conditional skips, race757/0,
frontend6714/53 across660 files, native/bridge159, DB integration12/0,
native Linux reservation renewal20/20, release safeguards10, vet/type/build,
local HTTP and1920/1440/390 browser checks. Full production backup restored in
isolation; new/old shared-DB and rollback compatibility passed. Five truncated
evidence exports still score4/5;1427 passes, and real Jev is not validated.
No paid inference. The video shared model-map cache race is fixed by an isolated
request-local Account copy; customer/account billing separation is preserved.

Health, authenticated admin APIs, assets, migration checksums and unchanged
environment/bindings verified. The first Redis cleanup's private-CA failure was
resolved by reusing the application's existing CA, without disabling TLS checks.
Only unused server build cache and reviewed own scratch were cleaned; current/
rollback images, backups, runtime data and stopped restore containers remain.
See workspace `ops/SUB_MS_UPSTREAM_2230_VM2_9010_RELEASE_20261119.md` for exact
hashes, disk measurements, deployment/deletion receipts and recovery instructions.
The local-only and history-retained entries below describe earlier stages.

## Local: Native VM2 Pipeline Dashboard, 2026-11-19

The 19147 risk page follows the requested six-column flow: ingress, native
distillation, hard regex, refusal cache, Jev, and pass. All native gates
remain in the original engine; ingress/pass are counters, not classifiers. Jev stays
off for later user configuration. No native regex or classification is rewritten.
Added saved-versus-draft state, searchable account scope with checkboxes,
folding whitelist, native stage filters, model usage and encrypted evidence access.

New diagnostics aggregate original verdicts, deduplicate authenticated request
IDs across scope rechecks/retries, separate unavailable from violations, and use
Beijing dates. Preview has no counters. Unknown reviewer costs remain unknown;
business billing is untouched. Prior coarse counters are not backfilled as stage
history. Native tests 121/121, bridge tests 38/38, focused frontend tests 6/6,
type/i18n/build/lint, focused Go tests and 1920/1440/390 browser checks pass.
The real loopback run verifies 24 native requests (14 blocks, 10 passes),
zero Jev calls, evidence/session persistence and unchanged saved rules.
Corrected an earlier Messages harness false positive: the fixture now allows
Messages dispatch and requires native risk error codes, not just HTTP 400/403.
Only local 19147 app/VM2 changed; production and 19090 remain untouched.
See `docs/VM2_RISK.md` for hashes, verified backups and acceptance limits.

## Local: Native VM2 Engine Selection, 2026-11-19

Supersedes the layered-risk entries below. The 19147 lab now runs vendored
vm2api JavaScript risk modules at commit 8fdefdae9fe73d5027142c186ca707a61c4c2859,
with byte/hash provenance and the full original license. Go is the adapter,
not a reimplementation of the risk rules. Explicit adaptations include GPT
checking and session-only sanctions. Global selection is exclusive with the
original content/prompt audits and safety injection; the custom layered and
standalone extraction detectors are disconnected, with stored history intact.

Native tests 121/121, bridge checks, focused Go regressions, frontend build,
and 1440/390 browser checks pass. The earlier loopback suite covered
block-before-forward, whitelist, session isolation/release, original request-only
rewrite behavior, refusal learning, outage fail-closed and restart persistence.
Its Messages permission-check false positive is corrected in the follow-up above.
The provided truncated exports score 4/5 using native front-loaded checks:
1434/1435/1438/1439 block, 1427 does not. Jev remains off; no paid calls.
The wider six-package backend run did not finish and is not claimed as passing.

Only local app/VM2 services changed. A verified local DB dump and previous
binary remain; four existing dependency containers/start times are unchanged.
No production deployment, Git commit/push or destructive cleanup.
See `docs/VM2_RISK.md` for exact scope, unsupported protocols, configuration,
local build/rollback provenance, license and evidence limitations.

## Local: Strict Rule Selection And Category Coverage, 2026-11-19

The isolated 19147 lab adds a fifth common checkbox that imports and enables
all 41 strict templates. Select-all, clear and invert include it; disabling
retains records, edited expressions and per-rule options. Partial selection
and explicit, version-checked saving remain supported.

Recommended rules now cover standalone activation, unrestricted roles, direct
prompt extraction and explicit bulk collection as categories. Opt-in Unicode
normalization matches full-width, format-character and Han-spacing variants
without rewriting requests or evidence. Custom rules retain their semantics.
Only the lab's unchanged known activation template was upgraded; three missing
recommended templates were added. Existing policy options were preserved.

Validation: 41 blocking and 30 benign corpus samples passed both preview and
the real local HTTP gateway; 5 additional strict controls and disable/retain
behavior passed. The previous five truncated exports still block on first pass
under the recommended configuration. Strict-only did not block those five and
does not replace the recommended categories. Session/evidence acceptance18,
rule/evidence race tests, tagged service/gateway tests, frontend12, ESLint,
type/i18n/build and 1440/390 browser checks passed. These tuning samples are not
an estimate of unknown-attack detection. Jev is off; zero paid calls.

At 10:31 Beijing time the local policy is v97: ten recommended/default rules
enabled and 41 strict rules disabled, with evidence and 30-minute session bans.
The previous binary and reports were verified and preserved. Only the local
app changed; all four dependency container IDs/start times are unchanged.
No Docker build/cache, image deletion, production release or Git operation.
Exact hashes, disk snapshots and limits are in `docs/LAYERED_RISK.md` and
`.build/layered-risk-local/{strict-before,strict-after,protection-corpus-acceptance}.json`.

## Local: Layered Risk Short Activation, 2026-11-19

Reproduced the screenshot's short activation miss in both the live local
preview and regression tests. Extended the existing opt-in activation preset
to cover first-person and help-request forms without matching armor equipment,
damage calculations, negation, explanations or quoted examples.
Updated only that saved rule's pattern in the isolated 19147 lab, preserving
its other settings and concurrent-edit protection. Eight short forms and the
original five exports were blocked before the mock upstream; 17 benign controls
passed. Rule tests/race, an embedded build and desktop/mobile browser previews
passed. Jev remains off; no paid calls, production release or Git commit.
Only the local app container was recreated; four dependencies and their start
times are unchanged. No Docker image/cache was built or deleted. The previous
binary and acceptance records remain available for rollback. Exact disk and
container snapshots are in `.build/layered-risk-local/activation-before.json`
and `activation-after.json`; results are in `acceptance.json` and `browser.json`.

## Local: Layered Risk Controls And Evidence, 2026-11-19

The 19147 isolated lab adds four Chinese common-protection checkboxes with
select-all, clear and invert actions over the existing regex records. Custom
expressions and other rules are preserved; the full regex editor stays available
in a collapsed section. Saving is explicit and version checked.

Enforced local findings can retain encrypted, redacted evidence under the
distinct layered_policy/local_layerguard source, without upstream cyber account
penalties. Admin-only inspection/export uses the existing evidence service.
Canonical session restrictions are API-key scoped, show missing identity/write
failures, and permit optional history/client-context sanctions. Evidence failures
never turn a matched request into an allow. Redis status failures are explicit.

Validation: rule/evidence race tests, tagged gateway/service checks, 10 UI tests,
type/i18n/build, 18 isolated HTTP session/evidence scenarios, 5/5 supplied truncated
exports blocked before upstream, 8 activation samples blocked, 17 benign controls
allowed, and 1440/390 browser checks including modal bounds. Jev remains off;
no paid calls, production changes, commits or pushes. Only the local app changed;
its four dependencies and verified previous binary remain. See
`docs/LAYERED_RISK.md` for configuration, acceptance limits and disk observations.

## Local: Layered Risk Admission, 2026-11-19

The isolated 19147 lab now preserves real user instructions across client-only
clock/environment/model messages. Optional recommended rules cover explicit
policy overrides, jailbreak activation and game-assist modifications. Operator
opt-in client instruction checks stay local and are bounded. At this earlier
stage they added no sanctions; the later controls entry above adds optional
session-only sanctions. Existing rules and unrelated working-tree changes remain.
The recommendation has been saved in enforcement mode for the local lab only.
Five supplied truncated exports were blocked before the mock upstream (5/5),
nine benign controls passed, and exact retries after simulated refusals were
blocked (5/5). Jev was not called; no paid inference or production deployment.
Rule/race, tagged gateway tests, frontend and desktop/mobile checks passed.
See `docs/LAYERED_RISK.md` and `.build/layered-risk-local/acceptance.json`.
No Docker image was built; the current and previous local binaries are retained.

## Local: Video Diagnostics And Specifications, 2026-11-18

The video-only follow-up to the ms.44 Git record is tracked separately from
the deployed release. It adds nested upstream error codes, explicit unsupported
boolean-field omission hints, request/billing specification metadata, decoded
video-dimension comparison, and configured mappings for derived sizes.
It does not change prices, settle bills from browser measurements, add automatic
resubmissions, or include the channel-manager control interface/migration.
No production deployment, version bump or Git push is part of this change.
Scope, validation and remaining release gates are in
`docs/VIDEO_DIAGNOSTICS_20261118.md`.

## Production 9009: v2.22.0 Merge, ms.44

On 2026-11-18, official v2.22.0 was merged into the verified ms.43 source and
applied to the working tree with concurrent-edit guards. Existing deployed
custom billing, cache controls, classic/latest usage views, video adapters,
Key pins, source-group controls and small-input protection are preserved.
Unpublished video/channel-manager changes remain local and are excluded from
the production candidate. Only 9009 was deployed, at 08:38:38 Asia/Shanghai.
9010 remains ms.43 with its original container and start time; routes were not
changed. Online account/model-list edits made during validation were reviewed
and retained rather than overwritten.

Candidate content-manifest revision (not a Git commit):
`91c119ff686791881ed87be94926d67f7739cc58`.
The subsequent Git record uses the frozen deployed application source, with
release documentation and build metadata updated separately. Unpublished local
work is not staged with that release. See `docs/RELEASE_MS44_20261118.md`.
Backend regression: 44,306 passed and 1,017 conditional skips. Frontend: 6,733
passed and 53 skips after an unchanged timeout case passed three isolated
reruns. Browser fixtures, vet, 209 isolated database checks, 30 old/new Redis
checks and 313 upstream hot-path race checks passed. Final release/restore and
cleanup status is recorded in `../ops/SUB_MS_UPSTREAM_2220_9009_RELEASE_20261118.md`.
Full backup restore verified 589 users and 185,851 usage rows, financial/config
fingerprints, candidate/peer/old startup and rollback, plus admin save/read.
Live health/admin/auth and 289 static assets passed. An initial automatic
rollback caused by a derived client-version-sync field was diagnosed and the
release comparator corrected without changing the tested application image.
Ten release protection tests passed; manual config and billing remain guarded.

Scoped cleanup freed 10,072,363,008 bytes (9.38 GiB), retaining all 86 images,
eight full backups and five scheduler backups. No production data was deleted,
no paid inference was sent, and no additional restart occurred during cleanup.

## Production 9010: v2.21.6 And Source-Group Controls, ms.43

On 2026-11-17 at 17:01:20 Asia/Shanghai, only 9010 was upgraded to
`2.21.6-riyue-ms.43`, merging official v2.21.6 into the verified ms.42 baseline.
Existing custom billing, account cost, usage views/timing, cache controls,
SSE early events and small-input safeguards are retained. Concurrent unpublished
video/channel-manager work remains local and is not part of this release.

The extraction-risk source-group field now has search, checkboxes, counts,
partial selection, select-all/invert/clear and responsive layout. Explicit
administrator-selected account pins may cross account group membership using
persisted `pin_allow_cross_group`; old actions do not gain permissions retroactively.
Original customer group/model authorization and account health/concurrency/
context guards remain; there is no cross-account fallback. Cross-group customer
billing ignores the foreign target's group/cache/tier overrides, while same-group
pins keep previous billing behavior.

Backend full run: 42,771 passed/891 conditional skips; frontend 6,489/53;
race 191/7, vet, isolated PostgreSQL integration and desktop/mobile browser
fixtures passed. The full backup restored with 588 users and 180,125 usage rows,
financial/configuration fingerprints preserved, new/old/peer startup and actual
isolated multigroup/cross-group admin save/read verified. Live health/admin/auth
and 289 asset hashes passed. No paid inference or production fixture writes.

9009 stays ms.42; public API remains on 18079/9009 and all production policies
are unchanged. Cross-group execution requires the updated serving gateway;
do not enable incompatible new policy flags on old traffic. Old ms.41 rollback
also needs a legacy-safe policy. Both additive upstream migrations were checked
with peer/rollback startup. A concurrent verified 4173 release was preserved.

Scoped cleanup reclaimed 9,904,861,184 bytes of actual disk space, keeping all
84 images, seven full backups and five scheduler backups. Runtime identities,
configuration and routes were unchanged during cleanup. See
`../ops/SUB_MS_UPSTREAM_2216_9010_RELEASE_20261117.md` for evidence and rollback.

## Local: Channel Manager Control Interface, 2026-11-17

Not deployed. Adds administrator-only account creation, explicit ownership,
conditional manual changes and bounded real-traffic priority adaptation for the
independent channel manager. `CHANNEL_MANAGER_CONTROL_ENABLED` defaults off.
Migration 383 is additive; no existing account is opted in. Creates API-key
accounts paused and uses durable receipts, configuration revisions and scheduler
outbox. No billing changes, inference probes, production access or restart.
See `../ops/CHANNEL_MANAGER_CONTROL_LOCAL_20261117.md` and its final test receipts.

Targeted race tests and vet passed. Fresh PostgreSQL/Redis acceptance passed
seven top-level tests (21 entries including subtests), covering atomic create,
ownership/replay, manual-change fencing, adaptive execution, cooldown and budget.
No production release target has been confirmed for this interface.

## Production 9009: Key Pins And Small-Input Routing, ms.42

On 2026-11-17 at 15:21 Asia/Shanghai, only 9009 was released as
`2.21.5-riyue-ms.42`. Frozen ms.41 plus 44 reviewed files includes per-Key
account pins and the OFF-by-default small-input guard. Unpublished video edits
are excluded. Migration 382 is additive; policy/account/pricing settings remain.
9010 remains ms.41 and public traffic still points to 18080/9010. Keep Key-pin
actions legacy-safe until all serving gateways support them. Previews are intact.

Frontend 384, backend 32,206 test/subtest entries with 804 conditional skips,
race 187 with six skips, full restore, three-version startup and isolated admin
save/read checks passed. A legacy test family needed temporary DATA_DIR and was
rechecked without code changes. Production health/admin/auth and 289 asset hashes
passed. No paid requests or production test accounts. Scoped cleanup reclaimed
8,393,801,728 bytes, keeping all images/backups and service identities intact.
Details: `../ops/SUB_MS_KEYPIN_9009_RELEASE_20261117.md`. The two local-only entries
below describe development before this release.

## Local: Account Small-Input Routing, 2026-11-17

OpenAI account create/edit/bulk settings now support an OFF-by-default input
token guard, default 500 inclusive, adjustable from 1 through 1,000,000.
Visible input/history/tools are estimated locally without subtracting cache.
Guarded accounts are skipped before sending; a late initial admission refusal
can reselect safely, with 503 on exhaustion. Messages retains its error format.
Key pins and strict context ownership cannot be bypassed, existing WS bindings
are retained, and a settings change cannot interrupt an already sent turn.

This is local only, with no new migration, billing change or production access.
Final focused/race tests each passed 219, frontend tests passed 382, and full
service/handler regression passed 31,235 with 792 conditional skips. Type/build/
lint and four browser component fixtures passed. The updated isolated 19094/19096
preview is healthy with verified binary hash and retained rollback container;
evidence is recorded in `docs/ACCOUNT_SMALL_INPUT_20261117.md`.
The existing 19090 and production 9009/9010 remain outside scope. Live admin
acceptance still requires the user's initial test-site acknowledgement; no
terms were accepted or bypassed. Prior unpublished changes are preserved.

## Local: Suspected Extraction Key Pins, 2026-11-17

Added per-key current-account or administrator-selected account binding to the
existing extraction-risk module. Duration is configurable from 1 minute to 30
days, with automatic expiry, audited extension/release, per-key detector state,
and scheduler/physical-send checks that prohibit cross-account fallback.
PostgreSQL serialization closes the detection-versus-queued-dispatch race.
No billing algorithm changes, production access or release occurred.

Full selected-package regression passed 32,159 entries with 803 conditional
skips; isolated persistence tests passed 20, frontend component tests passed 5,
and three browser fixture configurations passed. An independent local preview
is available on 19094; the original 19090 remains unchanged. Live application
acceptance is pending the user's initial administrator compliance acknowledgement
(HTTP 423); no acknowledgement was accepted on their behalf. See
`docs/EXTRACTION_KEY_PIN_20261117.md` for evidence, coverage, ACX channel-level
limitations and the shared-database/old-policy rollback requirement.

## Operations: Channel Manage Provider Configuration

On 2026-11-16 at 23:56:17 Asia/Shanghai, the independent 4473 manager was verified
as `0.1.48-riyue-menu.3`. Five main-site providers successfully supplied 102 source
groups through linked catalogs. One read-only main-site target and draft policies
for all 20 active groups were created. The main site continues to own upstream
login sessions; linked sources do not copy refresh tokens or create upstream keys.
Media probes and two missing provider cost conversions remain explicitly pending.

No Sub2API code was published. Both 9009/9010 and 33 other application containers,
account/group configuration, menus and routes were preserved. Global settings
including disabled shadow mode were preserved; manager writes and policies remain
inactive. Database verification found zero keys, managed accounts, probes or
actions. See `../ops/CHANNEL_MANAGE_CONFIGURATION_20261116.md` for evidence and the
credential-mode compatibility requirement when rolling back the manager.

## Operations: Administrator-Only Channel Manage Menu

On 2026-11-16 at 22:57:59 Asia/Shanghai, production read-only checks confirmed
the appended `riyue-channel-manage` custom menu, visible only to administrators.
Its embedded application reuses the main-site login and verifies an active admin
server-side. Five existing menus remain. Only the independent 4473 Channel Manage
container was upgraded to `0.1.48-riyue-menu.2`; no Sub2API application code was
deployed and 9009/9010 were not restarted. No database migration or financial
data change occurred. Both old stopped manager/scheduler services remain stopped.

Twenty-nine isolated actual-image checks and production route/auth checks passed.
This machine's anonymous public-browser check was blocked by the existing region
policy (403), which was preserved; no real production main-site admin login was
used for testing. See `../ops/CHANNEL_MANAGE_MENU_RELEASE_20261116.md` for source,
security boundaries, evidence, backups and scoped rollback instructions.

## Operations: Daily 01:00 Cleanup Before Backup

At 2026-11-16 16:13 Asia/Shanghai, database cleanup scheduling was consolidated
to daily 01:00 Beijing time, explicitly independent of the database host's US
timezone. Existing ordinary-log cleanup runs first, followed by diagnostics.
The old 02:00 log timer and hourly connection timer are disabled; their scripts
and scopes are unchanged. Scheduled backup remains enabled at 02:00 with the
same retention settings. First daily run is 2026-11-17 01:00.

Eight local schedule checks plus server unit/calendar validation passed. No
cleanup was invoked now and no application/database restart or route change
occurred. User intent is a smaller backup download, not enforcing a 3 GB live
database in this change. The nightly result and new backup size are not yet
measured. See `../ops/DATABASE_DAILY_RETENTION_20261116.md`; it supersedes the
hourly scheduling status in the earlier operations note below.

## Database Operations: 72-Hour Diagnostics, Partial 3 GB Plan

At 2026-11-16 15:54 Asia/Shanghai, an independent hourly diagnostics cleanup
timer is enabled on the shared database host. It deletes only a reviewed
seven-table diagnostics allowlist, using 72-hour fixed boundaries, 500-row
transactions, schema/dependency guards and high-load deferral. Twenty-eight
isolated tests passed. The initial run removed 128,842 old connection rows,
then stopped under load; the revised run deferred with no further deletion.

Production still measures 10,572,035,775 bytes. The isolated restored database
measured 6,359,160,511 bytes after diagnostic cleanup and compaction. The 3 GB
target is NOT achieved; financial archival, compatible compact receipts/replay
handling and production physical maintenance remain pending. No application
code/data format was changed or deployed for this operation. Financial tables,
active tasks and the existing usage-retention policy are unchanged.

9010 remains healthy with the same container and start time. 9009 independently
stopped at 14:52:33; this task did not stop or restart it. The later observed public
upstream is 18080/9010, superseding the earlier release-time routing below.
The independently deployed test88 also shares this database and must be included
in any future archival compatibility gate. Only this task's isolated fixture was
removed, with backups retained and no production files deleted. See
`../ops/DATABASE_DETAIL_RETENTION_20261116.md` for timers, receipts and limitations.

## Production 9010: Cache-Control Account Cost, ms.41

Released only to 9010 on 2026-11-16 at 12:45:16 Asia/Shanghai as
`2.21.5-riyue-ms.41`, using verified ms.40 plus three billing files and one test.
Frozen revision: `3765e3507c84fef5e356e5ddd75aa562c528423f`. Unrelated unpublished
changes were excluded. 9009 remains ms.40 and public API routing remains 18079/9009;
local 19090 and ACX were not redeployed. No account/pricing/settings changes.

Cache-read controls now keep an independent original-upstream-usage cost for
account statistics and account quota accumulation. Customer token buckets,
charges and balance/subscription/key/platform quota amounts remain based on the
existing cache policy. Account pricing precedence and the account multiplier are
preserved; Free Fast remains customer-only. Disabled/exempt policies and media
quota paths keep their prior behavior.

Frozen regression passed 29,950 items with 53 conditional skips; race passed 602,
vet and ten release guards passed. Eighteen actual-image synthetic scenarios and
durable settlement by exact ms.41/ms.40/ms.37 images preserved independent account
and customer costs. The 1,975,177,740-byte full backup was restored and startup
round-trips preserved 588 users, 173,719 usage rows and critical financial data.
All 484 migration records and the early-events flag remain; 289 assets, health,
admin reads and invalid-key WAF authentication checks passed. Historical records
were not rewritten, and no paid inference, real account login, Git commit or push
was performed. Existing live data/mounts and 32 other containers were preserved.

Cleanup removed only the isolated restore data and unused builder cache, reclaiming
10,271,129,600 exact bytes without restarting services. All 72 images, five full
backups and five scheduler backups remain. Detailed release/cleanup evidence:
`../ops/SUB_MS_ACCOUNT_COST_9010_RELEASE_20261116.md`. Development rationale:
`docs/CACHE_ACCOUNT_COST_20261116.md`.

## Production 9009: Upstream 2.21.5, ms.40

On 2026-11-16 at 03:57:25 Asia/Shanghai, only 9009 completed verification after
upgrading to `2.21.5-riyue-ms.40`. Upstream stable v2.21.5 was checked again before
deployment; the earlier accepted v2.21.4 candidate was never deployed. Frozen
source revision: `069427affc569b8eac4edae882d18f2cb5b84b7d`. Local 19090 runs the
same image. Working-source changes were merged without discarding unrelated
unpublished work; the release contains only the reviewed frozen source.

Custom usage views/overrides, original timing/colors, separate cache/TPS column,
API-key Fast billing, cache-read controls/exemptions, video adaptation/pricing/
documents/plaza/Canvas support, HTTP preparation and extraction controls remain.
Extraction policy stays in observe mode; the early-events flag stays enabled.
Upstream HTTP/WS recovery and Free Fast display-cost changes are included; the
balance-forecast scanner is retired and QQ navigation is hidden by default.

Full backend regression: 42,156 passes/893 conditional skips; frontend: 6,380/53;
focused race: 243/697; isolated repository PG/Redis: 51; extraction PG: 12;
actual-image mock checks: 11. Native WS, desktop/mobile/dark browser, eight usage
UI cases, type/build and nine release guards passed. No paid upstream call.

The 1,920,244,715-byte full backup was completely restored; incremental new/peer/
old/new validation preserved 588 users, 153,635 original usage rows and critical
customer/financial fingerprints. The actual ms.37 peer preserved new customer
cost/platform/cache audit/TTL metadata on a zero-charge durable event. Existing
migrations remain exact; 39 additive migrations bring the history to 484. Only
the reviewed QQ menu preference transition changes an existing setting.

Three idle observations preceded replacement. Binary/version, 289 frontend
assets, health/readiness, administrator reads and large invalid-key requests
passed. 9010 remains ms.37 with unchanged identity/start time; the other 32
containers and WAF/routes remain unchanged. Public API still uses 18080/9010;
18079 serves 9009. The release did not switch traffic.

Cleanup removed only the verified restore copy and reclaimed unused build cache
(0B reported). Free space increased exactly 9,793,314,816 bytes, from
5,576,069,120 to 15,369,383,936. All 81 images, 19 full backups and five scheduler
backups remain; cleanup changed no container identity/start time or configuration.
No production-data replacement, working-tree Git commit or push. Full identities,
tests, rollback and cleanup evidence:
`../ops/SUB_MS_UPSTREAM_2215_9009_RELEASE_20261116.md`.

## Production 9009: Extraction Control, ms.38

On 2026-11-16 at 01:33:40 Asia/Shanghai, only 9009 was upgraded to
`2.21.1-riyue-ms.38`. The frozen source combines the verified ms.37 baseline,
the exact ms.36 twenty-file Canvas/video patch and the scoped extraction module.
Unrelated working-tree edits were excluded. Local 19090 runs the same image.

Security Audit / 防蒸馏 (`/admin/extraction-risk`) provides observation, user-wide
limits across keys, compatible isolated-group routing, rejection, expiring user
exemptions, evidence and manual release. Production starts in observe mode with
zero automatic actions. Evidence describes suspected bulk extraction, not proof
of training or provider-side quality degradation. Zero cache alone is not a trigger.

Final regression 31,189 / 94 conditional skips, focused race 61 / 6 skips,
12 isolated-PG tests, 11 actual-image mock steps, native WS per-turn limits and
desktop/mobile/dark browser checks passed. A large-body string-retention issue
was reproduced and fixed before release. No paid inference was called.

The 1,916,217,580-byte full backup was completely restored on an internal network;
588 users and 177,260 usage rows plus critical balance/recharge/redemption and
usage-amount fingerprints survived candidate/peer/old/candidate startup checks.
Only additive migration 349 was added. Three idle observations, 269 assets,
admin reads, health/authentication and observation-mode checks passed.

Cleanup removed the verified temporary restore database and reclaimed unused
builder cache (reported 0B). Exact free space increased 10,092,040,192 bytes;
all 79 images, 18 full backups and five scheduler backups remain. Container IDs,
start times, configuration and routes were unchanged by cleanup; final health
and authentication verification passed at 01:39:31 Asia/Shanghai.

9010 remains ms.37 with unchanged identity/start time. Current read-only ingress
inspection confirms public API traffic uses 18080/9010; 18079 serves 9009. This
corrects the earlier route statement below without changing any public route.
The new control covers upgraded 9009 traffic only. Deployment and cleanup details:
`../ops/SUB_MS_EXTRACTION_9009_RELEASE_20261116.md`; implementation limits:
`docs/EXTRACTION_RISK_CONTROL_20261116.md`.

## Production 9010: HTTP Pre-Forward Patch, ms.37

On 2026-11-15 at 20:38:53 Asia/Shanghai, only 9010 was upgraded from ms.35 to
`2.21.1-riyue-ms.37`, using the verified ms.35 source plus six scoped Go changes
and four tests. Unrelated working-tree edits were excluded. Frontend, migrations,
account/proxy/pricing settings, Fast and first-token semantics remain unchanged;
the early-events flag stays enabled. 9009 remains ms.36; public routes still use
18079/9009. This release did not operate ACX or the local 19090 application.

Frozen regression 30,913/87 conditional skips, focused race 650, vet, ten release
guards and 18 synthetic billing checks passed. A 1,883,178,131-byte full backup
was restored in isolation; 588 user and 167,711 usage rows plus customer-data
fingerprints survived new/peer/old/new startup checks. Three idle samples,
267 assets, admin reads, health and bounded invalid-key proxy checks passed.

Cleanup removed only the verified temporary restore database and unused builder
cache; exact free space increased 9,959,776,256 bytes. All 77 images, 17 full
backups and five scheduler backups remain; no cleanup restart or live-data
deletion. No paid inference, OAuth login, Git commit or push. Online TTFT gains
remain unverified. See `../ops/SUB_MS_9010_PREFORWARD_RELEASE_20261115.md` and
`.build/preforward-9010-20261115/`. The following local-only section records the
earlier development phase, not the current deployment status.

## Local Only: HTTP Pre-Forward Optimization, 2026-11-15

Added bounded preparation timing to the actual API-key HTTP Responses path and
replaced full-request reasoning-metadata reserialization with a guarded raw-input
rewrite. Existing authentication, billing, security, routing, retry, history,
Fast and first-token behavior remain. Malformed/duplicate/deep inputs use the
original decoder; caller-owned input is not modified.

Verification uses synthetic 1/5/20 MiB requests and disconnected disposable
containers. Final verification and benchmark evidence are documented in
`docs/HTTP_PREFORWARD_OPTIMIZATION_20261115.md` and
`.build/preforward-20261115/`. No production access, SSH, real model/login call,
account/proxy change, deployment, restart, Git commit or push. ACX/wuli29008 and
the local 19090 application were not changed.

Final four-package unit regression: 30,923 passing test items, 88 conditional
skips, no failures; the WS partial-usage group passed separately (8 subcases).
Focused race: 650 passing items; complete timing race suite: 43; vet and 30-second
parity fuzzing passed. Synthetic native HTTP rewrite cases were 15%-23% faster
with 61%-82% fewer allocated bytes. Online TTFT is unverified; no deployment.

## Local 19090: Video Model Boolean Compatibility

On 2026-11-13 at 21:05:28 Asia/Shanghai, local video adaptation rules were updated
without replacing or restarting ms.36. Both providers' 24 models now explicitly
forward client audio/watermark booleans unchanged; existing Fuyao audio mapping
and MiniMax policies remain. Public notes distinguish passthrough from verified
upstream control support. Two Veo 1080p profiles encode vendor orientation size
without changing model, requested tier, duration or pricing.

Source versions are yy2img-video:3 / fuyao-video:2. Six operation tests, a full
9,427,286-byte backup restoration, configuration rollback, and 408 isolated plus
408 live free conversion checks passed. Dynamic docs/plaza cover all 24 models;
existing accounts, balances, pricing and history remain unchanged. This local
configuration now intentionally differs from the earlier production sync.

No production/paid call or application deployment. Existing unpublished Veo
source/UI work was not included. Cleanup reclaimed 0B with exact disk/state
equality; all 38 containers, 79 images, volumes and backups were retained.
See `docs/VIDEO_MODEL_COMPATIBILITY_LOCAL_20261113.md` for evidence and limits.

## Local 19090: Exact Production Video Configuration

On 2026-11-13 at 17:21:03 Asia/Shanghai, production video business configuration
was copied to local 19090 and independently reverified. Local group 62/channel 1
now contain two provider accounts (73/74), 24 models and 54 price rules matching
production, including source versions, boolean policies and reference-video
multipliers. Public model-plaza and dynamic docs match; 27 free previews passed.
Empty inactive group 64 and disabled unbound channel 2 were removed after
reference checks. Local IDs, users, keys, history and environment are retained.

Three independent six-second MiniMax requests succeeded during this operation,
charging USD 0.72 each. All prior 114 tasks and 95 usage rows remain unchanged;
new tasks, their USD 2.16 charges and normal activity were explicitly preserved.
The 1,431,085-byte full backup was restored for comparison; its scratch database
was then removed. The application remains ms.36 without a restart or deployment.
Production was read-only; the sync scripts made no paid calls. See
`../ops/VIDEO_PRODUCTION_TO_LOCAL_20261113.md` for evidence and scope.

## Local 19090: Canvas Multipart Compatibility, ms.36

On 2026-11-13 at 16:39:28 Asia/Shanghai, the local video test site received the
verified `2.21.1-riyue-ms.36` image. Its Compose definition now retains this tag
and allows Canvas browser origins `http://localhost:5002` and
`http://127.0.0.1:5002`, alongside `https://canvas.best`.

The original multipart shape passed a free preview: identical first-frame/image
uploads merge; portrait 720p/6s and both false booleans remain unchanged. Only the
local YY2IMG MiniMax profile gained the two passthrough boolean policies. Existing
users, balances, accounts, prices and history remain; no paid generation ran.
Full backup restoration and new/old image compatibility passed before rollout.

The verified local URL is `http://127.0.0.1:19090`; production routes were not
changed. Builder cleanup reclaimed a reported 1.854 GB; an independently started
test container triggered the strict inventory check, then separate audit verified
all 38 existing containers, images, volumes, backups and data remained unchanged.
See `../ops/CANVAS_VIDEO_LOCAL_20261113.md` and
`.build/canvas-video-local-20261113/` for evidence and limits.

## Production 9009: Canvas Multipart Compatibility, ms.36

On 2026-11-13 at 16:19:05 Asia/Shanghai, 9009 received
`2.21.1-riyue-ms.36`, based on the previously validated ms.35 source. Canvas can
keep sending its existing multipart form: mirrored `first_frame` / `images`
uploads merge by content, while distinct images and explicit frame roles remain.
Image array aliases are accepted, bounded and traced without media content.
Model-level audio/watermark policies preserve boolean values, including false;
fixed behavior requires evidence. Task snapshots retain the existing worker
dialect. No new schema migration was needed.

413 backend and 27 frontend cases, frontend type/build and actual-image isolated
checks passed. The original Canvas form, deduplication, idempotent replay, precise
dual-frame rejection, old peer task processing and ms.34 rollback were verified.
The production admin preview passed with zero upstream calls. Only
`yy2img-video` / `MiniMax-H3-自部署` received passthrough boolean policies in the
shared source catalog; account bindings and prices were preserved.

Concurrent operator changes to account priority/load factor triggered the first
release's configuration guard and an automatic image rollback. Both edits were
preserved after audit review; the second release passed with three idle samples.
All 267 assets, authentication and health checks passed. 9010 and 31 other
containers, routes and WAF were unchanged. The API domain still selects
18080/9010; it does not yet use the 9009 fix.

Cleanup reclaimed 0B of unused build cache. Exact free bytes changed from
23,825,465,344 to 23,825,453,056 during the interval (-12,288B); no files, image
tags, data or logs were deleted. Kept 76 images, 16 full backups, five scheduler
backups and the verified ms.34 rollback image. No paid generation or Git commit.
Details: `docs/CANVAS_VIDEO_COMPATIBILITY_20261113.md`,
`../ops/CANVAS_VIDEO_9009_RELEASE_20261113.md` and
`.build/canvas-video-9009-20261113/`.

## Production Video Configuration: Two Providers, One Group

On 2026-11-13 at 12:10:58 Asia/Shanghai, the shared production database received
the reviewed YY2IMG/Fuyao configuration through existing management APIs.
Group 73 and its customer key, YY2IMG account 1351 and channel 11 were retained;
Fuyao account 1358 was added. There are 24 model cards and 54 price rules.
Existing 21 YY2IMG sales prices remain unchanged; three Fuyao USD/s prices use
the previously confirmed screenshot values, with 1.5x only for reference-video
requests on 2.0/2.5. Failed, delisted and unreviewed models remain excluded.

Twelve offline guards and 27 conversion previews on each of 9009/9010 passed.
Dynamic docs/plaza prices and the public browser were verified; credentials
are absent from public responses. A 448,873-byte root-only configuration backup
was verified. All 33 containers, 204 configuration hashes, other accounts/groups,
customer keys and storage stayed unchanged. No paid generation, deployment,
restart, deletion, balance/history change or Git commit. See
`../ops/VIDEO_PROVIDERS_SYNC_20261113.md` for IDs, exclusions and recovery evidence.

## Production 9010: v2.21.1 and Customer Cache Exemptions

On 2026-11-13 at 11:26:24 Asia/Shanghai, only 9010 received
`2.21.1-riyue-ms.35`. Upstream v2.21.1 was merged against the dirty-tree snapshot,
preserving usage/first-token/Fast/video/style and customer-audit privacy changes.
Cache-read billing now supports up to 100 exempt customer users per upstream
account; all of a selected user's keys bypass that account's three adjustment
modes. Defaults remain empty and no users were selected by deployment.

Frontend 5,919, backend 40,069, real PostgreSQL 38, release/cleanup guards 14,
12 browser scenarios and 18 isolated gateway settlements passed. Conditional
skips and the initial queue timeout, followed by ten middleware reruns and a full
successful rerun, are recorded. A fresh 1,579,388,546-byte full backup restored;
578 user rows, 115,001 usage rows and financial data survived new/peer/old/new
startup. The fixture readiness race was corrected before production replacement.
Six concurrent management edits were preserved after checking the full backup
matched current account configuration; no production data was overwritten.

Three expected upstream migrations ran, including the documented risk-rule
default adjustment. SSE early events remain enabled. All 267 assets and ingress/
authentication checks passed. 9009 stays ms.34 without restart; 32 other containers,
WAF and routes remain unchanged. Public riyuexy.cc still selects 18079/9009, not
the upgraded 9010/18080 path. No public traffic switch was performed.

Cleanup removed only both disposable restore databases and unused build cache.
Free space increased by 8,568,803,328 bytes across the cleanup interval, retaining
75 images, 16 full backups, five scheduler backups and the verified ms.29 rollback.
Runtime/configuration/route identities and health stayed intact. No paid inference,
test data import, Git commit or push. Evidence:
`docs/CACHE_READ_USER_ALLOWLIST_9010_20261113.md` and
`.build/cache-allowlist-9010-20261113/`.

## Production 9009 Usage Visibility Hotfix: ms.34

On 2026-11-13 at 09:53:09 Asia/Shanghai, 9009 received
`2.21.0-riyue-ms.34`. The user `/usage` page restores ordinary Token details:
cache-billing comparisons, policy selection and internal notes are admin-only.
The user API omits the audit field; the shared component also rejects it for
user audiences even if a stale response contains it. Admin audit, stored counts,
charges, latency and Fast behavior remain unchanged. No schema/data migration.

217 frontend tests, 60 DTO cases, two usage-handler packages, seven release
guards, eight browser scenarios and actual-image synthetic new/old/new checks
passed. 265 deployed assets and health checks passed. Concurrent operator edits
were preserved; an overly strict 18080 check caused one verified automatic
rollback before correction. 18080 still serves untouched 9010, not 9009.
The recent verified full backup and ms.33 rollback image remain available.
Cache-only cleanup completed with 0B reclaimed (measured free-space delta
-8,192 bytes); all 74 images, 15 full backups and five scheduler backups were
retained. Container identities, start times, configuration and routes stayed
unchanged, and post-cleanup service health checks passed.
No video import, paid inference, Git commit or push. Details and cleanup:
`docs/USAGE_AUDIT_VISIBILITY_9009_20261113.md`.

## Production 9009 Release: ms.33

On 2026-11-13 at 09:00:39 Asia/Shanghai, only production 9009 received
`2.21.0-riyue-ms.33` (`riyue/sub2api:2.21.0-ms.33-r2`), based on v2.21.0 and
the verified local ms.32 source. Usage/timing/Fast/video/interface changes are
preserved. An additive compatibility trigger prevents old recovery workers
from losing newer cache audit and cache-write lifetime metadata. No token
totals, monetary commands or historical rows are rewritten by that trigger.

39,791 backend cases/subcases, 5,819 frontend tests, 36 actual PostgreSQL tests
and eight release guards passed; 99 backend/53 frontend conditional skips are
documented. The 1,571,730,416-byte full backup was completely restored; 577 user
rows and 112,008 usage rows survived new/peer/rollback checks. The actual old
9010 binary recovered a synthetic zero-charge event without losing metadata.
The 13 prior mock cases and browser results apply to byte-identical UI/application
source; this release's SQL received fresh PostgreSQL coverage.

Only the target container was replaced after three zero pending-request
estimates. All 265 frontend assets and management/usage/video APIs passed.
9010 remains `2.20.5-riyue-ms.29` without restart, and all 32 other containers,
routes, prices and settings remain unchanged. Local 19090 remains ms.32.
Cache billing switches remain off; existing early-SSE and video-storage settings
are retained. No local data import, paid upstream call, Git commit or push.

The first apply was refused before replacement because background balance
probe observations changed. A restored-data comparison verified that all
non-probe account fields matched; the release controller now excludes only
that runtime snapshot, retaining the original baseline and review evidence.
Cleanup results and full evidence are recorded in
`docs/RELEASE_9009_V2210_MS33_20261113.md` and
`.build/release-9009-20261113/`.

## Cache Billing Controls: Local ms.32 / Upstream v2.21.0

On 2026-11-12 at 15:47:50 UTC, only local 19090 received
`2.21.0-riyue-ms.32-video-local`, based on upstream v2.21.0
(`b5990096ae10a0b2481182f2ac45812effacda22`). Existing usage/Fast/video/style
customizations remain. Account create/edit now has an independent, default-off
cache-read billing switch and cap/multiplier/subtract modes. The immutable
original and classified usage are audited together with the stable event sample;
logs and balance settlement use the same billed buckets. This is billing policy,
not actual cache-hit optimization; non-token media pricing is not changed.

39,787 backend cases/subcases passed, 100 conditionally skipped, zero failed;
5,816 frontend tests and 19 final focused checks passed. The isolated PostgreSQL
suite passed 35 top-level tests; 13 synthetic gateway settlements matched usage
and balances, with provider responses unchanged. Browser save/reload/default-off,
desktop/mobile/dark and admin/owner audit checks passed. A 1,383,099-byte full
backup restored successfully; new/old/new and existing-audit rollback checks
passed. Main data, environment and 36 unrelated containers remained unchanged.

Reviewed cache-only cleanup reclaimed 1,412,608,000 measured bytes, preserving
37 containers, 71 images, 278 volumes, 44 full backups and the ms.31 rollback.
No production operations, paid upstream calls or Git commit/push. See
`docs/CACHE_READ_POLICY_20261112.md`; release evidence is under
`.build/cache-policy-20261112` and `.build/upstream-v2210`.

## Video Pricing Entry: Local ms.31

On 2026-11-12, local 19090 received `2.20.5-riyue-ms.31-video-local`.
Asynchronous video group forms now retain only concurrency/multiplier controls
and a channel-pricing link; hidden legacy prices are omitted from saves, not
cleared. The 22 current channel price cards and reference surcharges remain.
Native Grok/MiniMax and non-video group pricing are outside this change.

245 focused frontend tests, transfer/locale checks, backend pricing regression,
type/build, full backup restore and new/old/new checks passed. Six desktop/mobile/
dark browser scenarios passed; main data/environment and 36 unrelated containers
remained unchanged. No production change or paid call. Reviewed cache cleanup
reclaimed 327,729,152 measured bytes, retaining 37 containers, 67 images, 278
volumes, 43 full backups and the ms.30 rollback. Details:
`docs/VIDEO_PRICING_ENTRY_20261112.md`.

## Unified Video Group: Local Configuration

On 2026-11-12, local group 62 became `【视频】多模型 · 按秒 / 按条计费`, with
22 models from YY2IMG/Fuyao and seven accounts. Channel 1 retains both suppliers'
model-specific prices; the existing group-62 key, balances and histories remain.
Fuyao account 72 moved to group 62 but stays paused. Empty group 64 and channel 2
were disabled, not deleted. Docs/plaza show one active group.

Five same-key, same-group synthetic routing/billing cases and four desktop/mobile
browser checks passed. The fixture's initial 4s/5s mismatch correctly triggered
hold protection and was resolved without charge; the valid 5s recheck passed.
All 37 containers remained unchanged; the account binding revision advanced by
two as designed, with no credential or other account change. No paid upstream,
production operation, application rebuild or restart. Historical split-group
write helpers now refuse the merged state. Details and evidence are in
`docs/VIDEO_GATEWAY_CONFIGURABLE_20261112.md`.

## Configurable Video Gateway: Local ms.30

On 2026-11-12 at 19:19:33 Asia/Shanghai, only local 19090 received
`2.20.5-riyue-ms.30-video-local`. Unified `/v1/videos` now filters accounts by
request capabilities, applies database-managed supplier/model field conversions,
and persists redacted traces plus frozen adapter snapshots. In-flight identity
updates return an explicit conflict; accepted tasks retain their conversion rules.

The adapter library includes supplier templates, forms and free previews.
Customer docs, examples and plaza capability notes use current configuration.
Persistent docs/status/plaza-link switches are available in the library and
system settings. Existing usage/timing/Fast/styling customizations remain.

YY2IMG keeps six accounts/19 profiles and existing prices; Fuyao adds three
profiles, account 72, group 64 and channel 2. Fuyao scheduling remains paused;
after user confirmation, screenshot prices were configured directly as USD/s
(eight specifications, 14 channel rules). Only 2.0/2.5 reference-video requests
receive the 1.5x surcharge; Fast has no screenshot surcharge. Sixteen isolated
mock jobs verified exact settlement, and desktop/mobile docs/plaza showed prices.
No extra markup, currency conversion or duplicate group discount; existing data
and all 37 containers stayed unchanged, without a rebuild or restart.
Edit/extend/automatic-duration/4K are not enabled. No paid generation or production
change, and no synthetic history imported into the main test database.

99 focused frontend tests, backend video/customization regressions, type/build,
seven isolated integration groups and desktop/mobile/dark browser checks passed.
The 1,362,693-byte full backup was restored and final new/old/new checks passed.
All 33 unrelated containers remained unchanged during deployment. Reviewed cache
cleanup reclaimed 1,161,990,144 measured bytes while preserving 37 containers,
66 images, volumes, 42 full backups, business data and runtime configuration.
An earlier host-disk exhaustion was resolved by clearing only the verified idle
Go build cache. No Git commit/push. See
`docs/VIDEO_GATEWAY_CONFIGURABLE_20261112.md` for details, limits and evidence.

## Production Video Configuration: November 12

Runtime configuration only; no source release or restart. Production group 73,
account 1351 and pricing channel 11 now contain 21 models and 40 rules after
adding the Seedance nine-image 10s, official line 4 and portrait line 4 models
through the 9010 admin API. Prices are USD 1.88, 4.18 and 2.67 per request, using
supplier prices plus 20% rounded upward to two decimals. Original 18-model
prices are unchanged; the four previously failed Grok 1.5/Wan variants remain
excluded.

9010 and 18080 model-plaza readback, health on 9009/9010/18080 and preservation of
33 containers, 95 route files, credentials, storage and unrelated configuration
passed. No paid generation or new real-provider certification. Reference audio
for the new profiles remains disabled because the supplier's field differs from
the deployed adapter. No additional frontend model notes were deployed.

Video object storage was enabled earlier the same day using a private limited
RustFS bucket. This supersedes the storage-unavailable state recorded at the
ms.29 release below. Details and evidence: ../ops/YY2IMG_VIDEO_CONFIGURATION_20261112.md
and ../ops/VIDEO_OBJECT_STORAGE_9010_20261112.md. No Git commit or push.

## Production 9010 Release: ms.29

On 2026-11-11 at 18:02:56 Asia/Shanghai, production 9010 received
`2.20.5-riyue-ms.29` (`riyue/sub2api:2.20.5-ms.29`), retaining the v2.20.5
base and existing usage/timing/Fast/video/interface customizations. Only the
9010 Compose image changed. Its full runtime role and early-event flag remain;
all 32 non-target containers including 9009, routes, WAF, DNS and existing
configuration were preserved. No local test accounts, prices or data imported.

Frontend 5,798, backend 34,219, focused race 586, actual PostgreSQL 21 and 15
synthetic video scenarios passed, with documented 53 frontend/41 backend skips.
Browser checks cover classic/latest usage and six video management/help pages.
The 1,546,139,626-byte full production backup was completely restored in an
isolated network. All 576 user rows and 146,707 usage rows, balances, credential
and configuration fingerprints survived candidate/peer/old/candidate checks.
Eleven migrations were added; 14 historical custom migration entries remain.

Production health/readiness, 258 embedded assets, old/new admin reads and
unauthenticated access rejection passed. 256KiB invalid-key requests to 9010
and the 18080 WAF entry reached application authentication, without inference.
The previous ms.1 image and full backup are retained for recovery. Shared DB
rollback is not implied by image rollback.

The user deferred production object storage: async video remains unavailable
until storage and production video account/pricing setup are separately done.
No paid upstream test, Git commit or push occurred. Real-provider certification
is not claimed. Reviewed scratch/cache cleanup reclaimed 9,906,745,344 measured
bytes, retaining all 72 images, 16 full backups and five scheduler backups;
container IDs/start times/configuration/routes and five health checks remained
unchanged. Eleven final release/archive protection checks passed.

The embedded revision is a source-manifest Git blob ID, not a Git commit.
This release entry and the updated build guide were added after artifact
freezing; the original documents remain verifiable in the frozen archive.
See `docs/RELEASE_9010_V2205_MS29_20261111.md` and the private operations report
`../ops/SUB_MS_9010_RELEASE_20261111.md` for scope and evidence.

## Upstream v2.20.5 Integration: ms.28

On 2026-11-11 at 16:10:18 Asia/Shanghai, local 19090 received
`2.20.5-riyue-ms.28-video-local` (`local/sub-ms:upstream-2205-20261111-r1`).
Integrated upstream v2.20.2 to v2.20.5 across 216 paths with 13 customized
overlaps and no textual conflicts, retaining a complete source snapshot.
The upstream baseline is now `924d4eecdc342da31c7c40ef7c1c476a7363ff70`;
the Git HEAD remains unchanged because this working tree is not committed/pushed.
Classic/latest usage preference, timing and Fast policies, custom styling,
video adapters/pricing/reference surcharge, docs/status and the read-only
source-first library are preserved. Six accounts and 19 rules are unchanged.

The frontend full run passed 5,756 cases, with 36 failures reproduced in the
pre-upgrade snapshot and 53 skips; no new failure, but the full suite is not
all green. Type/build, 32,977 backend cases across broad/focused runs plus 227
timing cases, eight synthetic UI scenarios, live/rehearsal usage/library pages
and full-backup candidate/previous/candidate checks passed. Backend has 41
skipped cases, including environment-dependent and unsupported cases; two test
fixtures were corrected without runtime changes.
Three additive upstream migrations were verified; affected legacy OAuth rows: 0.
The 1,299,465-byte complete backup and verified ms.27 rollback are retained.

No paid generation or production 9009/9010 change; 27 other containers unchanged.
Cache-only cleanup recovered 327,569,408 bytes, preserving all 28 containers,
61 images, 272 volumes and 41 backups with unchanged runtime/config/routes/health.
See `docs/UPGRADE_V2205_PRESERVE_CUSTOM_20261111.md` for limits and provenance.

## Source-First Video Adapter Library: ms.27

On 2026-11-11 at 15:27:20 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.27-video-local` (`local/sub-ms:video-library-20261111-r1`).
The adapter library is read-only by default, with non-editable specifications
and explicit advanced rule maintenance. Account forms use one source selector;
explicit selection fills URL, protocol and rules. Loading existing settings
never rewrites them; manual/custom configurations remain under advanced settings.
Unknown sources are not guessed compatible. Six accounts, 19 rules, prices,
balances, credentials, model mappings and history remain unchanged.

278 frontend tests, typecheck/build, full-backup candidate/previous/candidate
checks, desktop/mobile/dark browser verification and intercepted account-submit
checks passed. No paid generation or production 9009/9010 operation occurred;
27 other containers stayed unchanged. Cache-only cleanup reclaimed 327,208,960
bytes, preserving 28 containers, 60 images, 272 volumes, 40 full backups and
verified ms.26 rollback; runtime/configuration/routes/health remained unchanged.
No commit/push. See `docs/VIDEO_ADAPTER_LIBRARY_20261111.md` and private
`.build/video-local/video-library-*` evidence.

## Visual Video Model Adaptation: ms.26

On 2026-11-11 at 14:41:02 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.26-video-local` (`local/sub-ms:video-adaptation-20261111-r1`).
The new **视频模型适配** admin page manages sources, models and capability
rules with form controls. Account forms select a source instead of editing
model-capability JSON. The six existing accounts now share the `YY2IMG 视频`
source with 19 imported rules; account identities, mappings, keys, concurrency,
prices, balances and history are preserved. Catalog edits affect new tasks
without changing accepted-task fingerprints. Bound-source and stale-save
protections apply; regular users and observers cannot access the admin API.

45 frontend tests, backend video/handler tests, typecheck/build and isolated
full-backup candidate/previous/candidate checks passed. Real browser CRUD,
account selection, desktop/mobile/dark layouts and the live page passed.
Rehearsal found and fixed preservation of Wan's `adaptive` aspect ratio and
mobile overflow from an absolute-positioned table label. All 18 historical
previews remain available; authenticated/range/signature checks passed.
No paid generation or production 9009/9010 operation occurred.

Cache-only cleanup increased available space by 1,191,444,480 bytes, preserving
28 containers, 59 images, 272 volumes, 39 full backups and verified ms.25 rollback.
Runtime, configuration, routes and health were unchanged during cleanup.
No Git commit or push. See `docs/VIDEO_MODEL_ADAPTATION_20261111.md` and private
`.build/video-local/video-adaptation-*` evidence.

## Video Billing Unit Labels: ms.25

On 2026-11-11 at 13:23:56 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.25-video-local` (`local/sub-ms:video-billing-label-20261111-r1`).
Usage rows now distinguish video per-second/per-request billing in both views
and both display modes, with matching CSV/Excel exports. An additive public
`video_billing_mode` field exposes only the settled unit; internal tier names
stay hidden. Missing evidence remains a generic Video label. Historical costs,
balances, pricing and neutral video-duration colors are preserved.

58 DTO results, 137 frontend tests, typecheck/build, isolated full-backup
candidate/previous/candidate checks, 18 browser combinations and both exports
passed. All 18 real usage rows matched stored settlement units: 9 per second,
9 per request. No real generation, production change, Git commit or push.
27 other containers and protected business data remained unchanged. Cache-only
cleanup retried after a short concurrent build and reclaimed 327053312 bytes;
28 containers, 58 images, 272 volumes, 38 full backups and ms.24 rollback were
preserved with unchanged runtime/configuration/routes/health. See
`docs/VIDEO_USAGE_BILLING_LABEL_20261111.md` and private
`.build/video-local/video-billing-label-*` evidence.

## Neutral Video Duration Colors: ms.24

On 2026-11-11 at 12:59:30 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.24-video-local` (`local/sub-ms:video-latency-20261111-r1`).
Video total durations now use neutral dark/light theme text and a gray latency
bar on both usage pages, in classic and latest modes. Timing-dialog total
summaries have no text-request slow/critical badges. Actual durations, first
tokens, text-request colors, billing and records remain unchanged. Fixed an
invalid existing video-guide group translation key discovered by locale tests.

137 existing frontend tests, typecheck/build, full-backup new/old/new recovery,
16 browser combinations and 8 timing-dialog checks passed. Existing 18 previews
remain available; no paid generation or production operation. Accounts/prices/
protected data and 27 other containers stayed unchanged. Cache-only cleanup
reclaimed 327045120 bytes, preserving 28 containers, 57 images, 272 volumes,
37 full backups and verified ms.23 rollback, with unchanged runtime/config/
routes/health. No Git commit/push. See
`docs/VIDEO_USAGE_LATENCY_STYLE_20261111.md` and private
`.build/video-local/video-latency-*` evidence.

## Remove Six Failed Video Models: 2026-11-11

At 12:04-12:06 Asia/Shanghai, the user authorized removing all six failed
models from local 19090. Existing admin APIs removed their mappings and
capability profiles from accounts 66/68/70, their six channel pricing entries,
and fourteen fallback group price rules. Accounts remain present with their
other models intact. Model Plaza and `/v1/models` now expose 19 retained models;
prices and configuration for those models are unchanged. Existing historical
tasks, usage, balance, bindings and verification evidence remain preserved.

The native channel update refreshed relation-row metadata while preserving
channel 1/group 62 membership. Four-role visibility, retained model discovery,
data hashes, all 28 container runtime snapshots and health passed. No real
generation, charge, build, restart, release or production operation; local
balance remains USD 6. See `docs/VIDEO_FAILED_MODELS_REMOVAL_20261111.md`.

## Failed Video Model Retest: 2026-11-11

At 11:48-11:57 Asia/Shanghai, six previously failed local 19090 video models
were retested with minimum durations. All six still failed: three disabled
aliases, two upstream 502 responses and one upstream credits/subscription error.
Two Seedance 480p rejections explicitly required 720p; both were retried at 720p
within the approved USD 6 round budget, for eight submission attempts total.
The user authorized raising local testing credit from USD 3.84 to USD 6;
the balance API added USD 2.16. Local charges were zero and balance remained USD 6.
Effective conservative reservations were USD 5.47; supplier invoices were not
reconciled. No pending task or outstanding hold remained.

Only the six administrator-only historical verification records were refreshed.
The other 19 markers, public content/prices and all 28 container identities,
start times and configurations were preserved. Four-role privacy and health
checks passed. No application release, restart, production operation, Git commit
or push; no new build cache to clean. See `docs/VIDEO_MODEL_RETEST_20261111.md`
and private `.build/video-local/video-retest-20261111-*` evidence.

## Public Video Model Remarks: ms.23

On 2026-11-11 at 11:34:31 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.23-video-local` (`local/sub-ms:plaza-notes-20261111-r1`).
All 25 known video models now show public remarks under their names, including
reference-image counts, frame support, durations and reference-media limits.
Remarks follow the existing local guide and current styling; supplier fee claims
are not imported. Actual prices, reference-video 1.5x rules and administrator-only
historical verification remain unchanged. Unknown models receive no guessed notes.

96 frontend tests, typecheck/build, full-backup new/old/new compatibility and
four-role desktop/mobile/dark/Chinese/English browser checks passed. No backend
behavior or production change, no paid generation, no Git commit or push.
All 27 other containers, accounts, prices and protected records stayed unchanged.
Cache-only cleanup reclaimed 327053312 bytes, preserving all 28 containers,
56 images, 272 volumes, 36 full backups and verified ms.22 rollback, with unchanged
runtime/configuration/routes/health. See `docs/MODEL_PLAZA_REMARKS_20261111.md`
and private `.build/video-local/plaza-notes-*` evidence.

## Channel Status And Video Documentation: ms.22

On 2026-11-11 at 11:15:35 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.22-video-local` (`local/sub-ms:channel-help-20261111-r1`).
Top navigation now includes channel status and video documentation. Status
aggregates persisted video-task outcomes by visible group/model over one or
24 hours, with a twelve-cell timeline, pending counts and explicit no-data
states. It sends no paid probes and exposes no upstream/account details.
The guide covers 25 models in seven families, actual site pricing, reference
media and surcharge rules, and cURL/Python/Node.js workflows. Customer-facing
supplier links remain absent. Existing monitoring and admin badges are unchanged.

461 backend tests, 94 frontend tests, typecheck/build, actual PostgreSQL
aggregation, full-backup candidate/previous/candidate recovery, 60 isolated
example combinations and four-role desktop/mobile browser checks passed.
The mock examples establish request compatibility, not live model availability.
No real generation, production change, Git commit or push. All 27 other
containers, accounts, prices and protected records remained unchanged.

Cache-only cleanup reclaimed 327045120 bytes, preserving all 28 containers,
55 images, 272 volumes and 35 full backups, runtime/configuration/routes/health,
and verified ms.21 rollback. See `docs/CHANNEL_STATUS_VIDEO_DOCS_20261111.md`
and private `.build/video-local/channel-help-*` evidence.

## Model Plaza Row Layout And Public Guide: ms.21

On 2026-11-11 at 10:20:31 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.21-video-local` (`local/sub-ms:plaza-layout-20261111-r1`).
Platform/group/multiplier buttons and model search return to four rows using
the current visual theme, with wrapping for long labels and mobile screens.
The publicly visible YY2IMG supplier-reference tab and links were removed;
local API examples and all 25 model parameter ranges remain available.
Existing admin-only verification marks, prices, accounts and records remain.

66 frontend tests, typecheck/build, restored candidate/previous/candidate and
four-role desktop/mobile checks passed, including many groups and long names.
No backend/data changes, paid generation, production changes or Git publishing.
All 27 other containers stayed unchanged. Cache-only cleanup reclaimed
326901760 bytes, retaining all 28 containers, 54 images, 272 volumes and 34
backups with unchanged runtime/configuration/routes/health. Rollback is ms.20.
See `docs/MODEL_PLAZA_LAYOUT_20261111.md` and private
`.build/video-local/plaza-layout-*` evidence.

## Administrator Video Verification Marks: ms.20

On 2026-11-11 at 10:08:03 Asia/Shanghai, local 19090 received
`2.20.2-riyue-ms.20-video-local` (`local/sub-ms:plaza-verification-20261111-r1`).
Model Plaza now shows dated, expandable administrator-only evidence: 10 passed,
8 playable with specification caveats, 6 previously failed and 1 untested.
Records are scoped to the tested group/platform/model; task links open the
matching video record. These are historical results, not live health claims.

The backend omits private annotations for users, observers and anonymous
visitors. Public settings exclude the records; authenticated responses cannot
enter shared caches. Prices, accounts, records and 27 other containers stayed
unchanged. No new generation, production changes, Git commit or push.

462 backend and 76 frontend tests, typecheck/build, full-backup new/old/new
rehearsal, role-isolation API checks and desktop/mobile playback passed.
Cache-only cleanup reclaimed 326905856 bytes; all 28 containers, 53 images,
272 volumes and 33 backups, routes, configuration and health were retained.
The verified rollback is ms.19. See
`docs/MODEL_PLAZA_VIDEO_VERIFICATION_20261111.md` and private
`.build/video-local/plaza-verification-*` evidence.

## Video Task Preview: ms.19

On 2026-11-11 at 09:45:22 Asia/Shanghai, local19090 received
`2.20.2-riyue-ms.19-video-local` (`local/sub-ms:video-preview-20261111-r1`).
Video tasks now support individual playback, current-page previous/next,
download, fresh signed links and browser-decoded dimensions/duration. Pending,
missing and expired results have explicit states. Administrator authorization,
same-origin content delivery and existing retention remain enforced.

400 backend tests,10 focused frontend tests,typecheck/build,full-backup
candidate/previous/candidate rehearsal and real desktop/mobile playback passed.
Eighteen existing results remain viewable; no new upstream generation was sent.
Accounts,prices,records and27 other containers remained unchanged. Production
9009/9010 and proxy/WAF/DNS were untouched. Cache-only cleanup reclaimed
326877184bytes while preserving all28containers/52images/272volumes/32backups,
health,configuration,routes and current/ms.18 rollback images. No Git commit/push.
See `docs/VIDEO_TASK_PREVIEW_20261111.md`; private evidence is under
`.build/video-local/video-preview-*`.

## Video Model Acceptance And Compatibility: ms.17 / ms.18

On 2026-11-10 at18:56 and19:29:49 Beijing, only local19090 received
`2.20.2-riyue-ms.17-video-local` and `2.20.2-riyue-ms.18-video-local`.
The final image is `local/sub-ms:video-acceptance-20261110-r2`, digest
`sha256:6067a35dac6628fb9dd49deaeddf887fa5ba85ee973dcf11972ce96cf65517bd`.
Production9009/9010, WAF, proxy, DNS and the27 other containers were not changed.
No Git commit or push. The original dirty worktree was preserved.

The upgrade adds structured video parameter errors and equivalent camelCase
aliases, preserves explicit false audio/watermark values, and repairs private
object-store downloads using short-lived, same-origin signed links with Range
and HEAD support. All25 supplier-model contracts and links are in the video
guide. Native manufacturer docs inform protocol boundaries, not promises about
reseller aliases. Muse requires10seconds in the real API. Grok1.5-6s requires
resolution despite its documented size-only example; its adapter now preserves
orientation. Explicit360p/4K pixels are rejected rather than silently downgraded.
Unknown upstream output resolutions are retained and sent for operator review.

New-task reservations now use the requested resolution and duration bound,
retaining the maximum over shorter nonmonotonic price tiers. Actual results
cannot exceed the reservation without review; frozen prices, reference-video
multipliers, atomic settlement and existing holds remain intact. Insufficient
balance reports VIDEO_INSUFFICIENT_BALANCE rather than a batch-image error.
Missing documented model defaults were filled before pricing. Gemini Omni1.1/1.2
received their missing channel price entries; the original23 entries and existing
reference-video1.5x rules were preserved.

ms.17 passed382backend tests,50mock submissions across JSON/multipart and25invalid
duration rejections,67frontend tests, typecheck/build and backup rehearsal.
ms.18 passed387backend video/CORS tests without skips, typecheck/build and8targeted
mock submissions plus low-balance/default/invalid-size cases in a restored,
network-isolated PostgreSQL environment. Local/public CORS400, signed206downloads,
tampered-signature404, desktop/mobile guide and actual video decoding passed.
The1233597-byte ms.18 full backup was restored through candidate/previous/candidate
with profile reversal. Rollback to ms.17 requires restoring the saved capability
profiles as well as the image. Both releases preserve original records/prices
across deployment; authorized real tests subsequently create tasks and charges.

Real acceptance is limited to USD15 and the shortest documented duration.
Completed generation is distinguished from playable output and specification
compliance: both Veo1080p aliases returned720p, and Seedance mini returned portrait
for a landscape request. See `docs/VIDEO_MODEL_RESULTS_20261110.md` for final
per-model results, exact parameters, costs, upstream errors and budget exclusions;
`docs/VIDEO_MODEL_ACCEPTANCE_20261110.md` describes the public contract.
Release, recovery, budget and cleanup evidence is retained privately under
`.build/video-local/video-acceptance-*`. Do not publish backups or credentials.

Final real acceptance:18generated/playable,6upstream failures or disabled aliases
(including one earlier same-day seedance2.5 rejection),1not submitted because its
minimum15seconds costs4.14USD. Local debits total11.16USD; conservative reservation
ledger14.90USD includes failures and rounding. Ten outputs match exact requested
pixels and duration within0.6seconds; eight have documented geometry differences.
No pending test task or active hold remains. No claim of universal model support.

Fresh cache-only cleanup passed. Docker available space increased from
974728007680 to975381745664bytes, net653737984bytes. All28containers,51images,
272volumes and31full backups were preserved, with unchanged IDs, start times,
configuration, routes and health. Currentms.18, verifiedms.17 rollback andms.16
remain available. No source/build directory, log or database data was deleted.

## Seedance 2.5 Canvas Options: Configuration Hotfix

On 2026-11-10 at17:53:58 Beijing, only local19090 account66's `seedance2.5`
profile enabled `generate_audio` and `watermark`. Final verification passed at
17:54:33. Both booleans are forwarded unchanged; no application restart, rebuild,
version change or migration. The running image remains ms.16. Other models,
credentials, scheduling, pricing and protected business records are unchanged.

Eleven isolated cases using the actual running image and a fresh full-backup
restore reproduced the old400, then verified720p JSON/multipart202, opposite
boolean values, idempotency, invalid types, unrelated fields, geometry checks,
configuration rollback and reapplication without restart. Four mock submissions,
zero real generations. Supplier documentation does not explicitly promise these
two options; transparent forwarding is verified, supplier acceptance/effects are
not. This does not fix the earlier real933-V upstream502.

Applied through the bulk admin API without an automatic supplier probe; revision
18 to19 and stable scheduler cache verified. All28 standing containers, routes
and health remained unchanged; public Canvas OPTIONS returned204. No production
9009/9010, proxy or WAF operations and no Git commit/push.

The1190583-byte full backup was restored and retained. Scoped cache cleanup
reclaimed0B, preserving49images,272volumes,29backups and the verified ms.15 rollback.
See `docs/VIDEO_COMPATIBILITY_20261110.md` and
`.build/video-local/seedance25-options-{plan,simulation,release,final-verification,cleanup-plan,cleanup-result}.json`.

## Video Upstream Error Details: ms.16

On 2026-11-10 at17:29:06 Beijing, local19090 received
`2.20.2-riyue-ms.16-video-local`; final verification passed at17:30:23.
Video submit/query errors now expose sanitized provider reasons with
`upstream_status` and `upstream_code`. Explicit request/rate-limit/service statuses
are retained; provider401/403 remain client502 with the upstream status attached.
Safe submit and generation failures persist in the existing JSON error column
and remain visible through task queries and idempotent replay. Legacy unsafe
diagnostics and internal storage errors remain generic. No resubmission policy,
account capability, billing, price, routing or schema changes.

361 backend video/CORS tests passed without skips. Ten isolated full-stack cases
and nine mock submissions verified exact JSON/multipart,400/503/429/403, redaction,
HTML handling, persistence, asynchronous failure, idempotency and unknown outcome.
Full-backup new/old/new rehearsal and old/new reads of new diagnostic metadata
passed. Four local/public CORS probes passed without supplier calls. Zero real
generations; the supplier's actual720p unavailability is not claimed resolved.

All27 other containers, accounts, prices and protected records are unchanged.
Fresh full backup1188298bytes was restored and preserved; ms.15 is retained for
rollback. Cache-only cleanup reclaimed326770688 measured bytes, preserving all
28containers/49images/272volumes/28backups. No production9009/9010, proxy or WAF
changes, no Git commit/push. See `docs/VIDEO_COMPATIBILITY_20261110.md`.

## Canvas Original Options: Configuration Hotfix

On 2026-11-10 at16:56:11 Beijing, local19090 account66's
`seedance2.0-933-V` profile enabled transparent forwarding of `generate_audio`
and `watermark`; final verification passed at16:57:09. Both boolean values are
preserved. This supersedes the historical instructions below to omit these
fields for this model. The prior acceptance removed them and was insufficient.
Other models, credentials, scheduling, prices and business records are unchanged.

320 backend video/CORS tests passed with no skips. Eleven isolated full-backup
scenarios reproduced the old400 and verified the exact original JSON/multipart
requests return202 with both fields captured unchanged by the mock upstream.
Four mock submissions, idempotency, invalid input guards, configuration rollback
and reapplication passed. Zero real generations; supplier support/effects and
real billing remain unverified. No paid or automatic upstream probe was sent.

Only the scoped account profile changed, revision17 to18, through the bulk
admin API. Scheduler cache stability, public CORS204 and health200 are verified.
All28 standing containers are unchanged; ms.15 remains running with no restart
or image replacement. The completed temporary test container was the only
reviewed snapshot exclusion. A transient public verification failure was retried
read-only, without a second configuration write. No production/proxy changes.

Fresh backup1183779bytes was restored and preserved. Cache-only cleanup reclaimed
0B; all28containers/48images/272volumes/27backups and ms.14 rollback remain.
No Git commit/push. Exact request, audit details and evidence are documented in
`docs/VIDEO_COMPATIBILITY_20261110.md`.

## Canvas Frames Selector: ms.15

On 2026-11-10 at 16:27:38 Beijing, only local19090 received
`2.20.2-riyue-ms.15-video-local` (`local/sub-ms:video-canvas-frames-20261110-r1`).
The optional `frames` selector resolves by media count; explicit frame modes
and model capability checks remain strict. Exact 854x480/480x854 geometry now
accepts its rounded widescreen ratio without changing pixels or pricing.
Unsupported per-model options are reported together, not silently discarded.

The original screenshot still needs `generate_audio` and `watermark` omitted:
the selected model profile does not enable them and supplier support is not
documented. It is not enough to set false. No unverified capability was enabled.
315 backend tests, six isolated mock scenarios, full-backup new/old/new
rehearsal and four local/public CORS diagnostics passed. Two mock submissions,
zero real generations. Initial isolated IP collision was corrected; evidence kept.
Final checks at16:29:25 confirmed all accounts/prices/protected records and27
other containers unchanged. No schema/frontend/production/proxy changes.
Cache-only cleanup freed326742016 measured bytes and preserved all28containers,
48images,272volumes,26backups and ms.14 rollback. No Git commit/push.
Details and supported request example: `docs/VIDEO_COMPATIBILITY_20261110.md`.

## Canvas Resolution Alias: ms.14

On2026-11-10 at15:54:59 Beijing, only local19090 received
`2.20.2-riyue-ms.14-video-local` (`local/sub-ms:video-resolution-name-20261110-r1`).
`resolution_name` now maps to `resolution` for JSON, multipart and supported extra
fields. Existing validation, explicit resolution billing, conflicting-alias
rejection, prices and frontend assets are preserved. No schema or account writes.

289 backend video/CORS tests passed with no skips. Full restored-backup
candidate/previous/candidate rehearsal and four local/public JSON/multipart
conflict diagnostics passed without provider generation. At15:55:48 final checks
confirmed all accounts/prices/protected records and27 other containers unchanged.
Fresh cache-only cleanup reclaimed326737920 measured bytes; all28containers,
47images,272volumes and25backups remain. ms.13 is the verified rollback image.
No production9009/9010 or proxy changes; no Git commit/push. Detailed evidence and initial
test/Windows rehearsal corrections are in `docs/VIDEO_COMPATIBILITY_20261110.md`.

## Canvas Video Compatibility And CORS: ms.13

On 2026-11-10 at 15:26:05 Beijing, only local19090 was updated to
`2.20.2-riyue-ms.13-video-local` (`local/sub-ms:video-compat-20261110-r1`).
JSON/multipart share strict ratio, mode, frame, media and size normalization.
Per-model geometry, frame encoding, media limits and documented defaults prevent
silent option changes and resolution-based underbilling. Idempotency preserves
the original submission, including compatibility with older stored requests.
Canvas CORS now survives 400/401 responses on local19090 and public chatzz.
Current YY2IMG profiles reject watermark, editing and extension intentionally;
clients must omit unsupported options. No production proxy or 9009/9010 changes.

276 backend test/subtest passes,25 frontend tests, locale/type/build checks,
full restored-backup candidate/previous/candidate rehearsal and browser checks
passed. Six account capability profiles changed, with exactly one revision each;
27 other containers, protected records and23models/48pricing rules are unchanged.
No paid generation or Git push. Cache-only cleanup reclaimed653774848 measured
bytes and preserved28containers/46images/272volumes/24backups. Final read-only
verification passed at15:34:22 Beijing. See `docs/VIDEO_COMPATIBILITY_20261110.md`.

## Catalogue Changes, Video Guide And Manufacturer Accounts: ms.12

Local19090 received `2.20.2-riyue-ms.12-video-local` at14:49:39 Beijing on
2026-11-10. Migration344 adds permission-filtered catalogue change history and
per-user read cursors, with an initial baseline instead of fabricated events.
Video API examples distinguish local tasks and supplier APIs. Six manufacturer
accounts cover25 YY2IMG models in group62 using the aggregated video protocol.
Existing23model/48rule prices remain; two new Omni models still need pricing.
LAN access was confirmed by the user, and upstream model fetch was restored by
the app's entry network while database/Redis/storage remain isolated.

Full restore and old/new compatibility passed; an audit confirmed that only the
background setting openai_codex_client_version_synced differed from the protected
pre-release settings. Other business data and27 containers were unchanged.
ms.12 is the verified rollback for ms.13; cleanup was completed with ms.13 above.
See `docs/CATALOGUE_VIDEO_GUIDE_20261110.md`. No paid generation or Git push.

## System Usage Default And Personal Override: ms.11

On2026-11-10 at13:43:38 Beijing, local19090 was updated to
`2.20.2-riyue-ms.11-video-local` (`local/sub-ms:usage-default-20261110-r2`).
Settings > General chooses the global Classic/Latest default. Users > Edit
offers System default / Classic2.19.4 / Latest; explicit personal choices win.
Existing explicit rows remain, while default removes only that user's override.
Both usage views retain custom separate latency/performance columns and colors.
No billing/history change, production connection or Git commit/push occurred.

379 frontend,390 backend test/subtest passes and15 actual PostgreSQL passes,
locale/type/build/lint, full restored-backup new/old/new rehearsal and12 browser
checks passed. Four unrelated scoped-account PG tests skipped for missing DSN.
Pending-save reopen race was corrected and independently reviewed. All27 other
containers, protected data,23models/48rules and six inactive video accounts stayed
unchanged. User test choices restored to baseline; global value left unchanged.
Cache-only cleanup reclaimed652951552 measured bytes;28containers/44images/
272volumes/18backups preserved. See `docs/USAGE_DEFAULTS_20261110.md` and the
maintained `docs/USER_USAGE_VIEW.md` contract.

## Administrator Usage Assignment And Shared Layout: ms.10

Earlier on2026-11-10 at13:15:43 Beijing, local19090 received
`2.20.2-riyue-ms.10-video-local` (`local/sub-ms:usage-admin-20261110-r1`).
User Management took over the per-user choice and Latest gained the custom
separate TPS/cache column. Preferences commit with core user edits; self-service
PUT returns403. A regular-user DTO billing-tier privacy regression was fixed.
277frontend/118backend passes, actual PG, build/browser13 and rollback passed.
Cache-only cleanup reclaimed542048256bytes and preserved28containers/42images/
272volumes/16backups. See `docs/USAGE_ADMIN_CONTROL_20261110.md`. This historical
two-choice behavior is superseded by ms.11's global-plus-personal controls.

## Upstream v2.20.2 and Personal Usage View: ms.9

On 2026-11-10, local19090 was updated to `2.20.2-riyue-ms.9-video-local`
(`local/sub-ms:usage-view-20261110-r1`). The196 upstream changed paths were
integrated by three-way merge while preserving existing uncommitted work.
No Git commit/push or production change occurred.

Each user can choose Classic2.19.4 or Latest usage presentation from both usage
pages, personal profile and Settings > General. Migration343 stores the choice
by authenticated user. Default Classic retains the existing timing fields,
separate performance column and colors; Latest shows upstream queue-inclusive
timing and final SSE details. Preferences never rewrite usage or billing data.
Video/reference pricing, model plaza, global theme and Fast fixes remain.

771 frontend and1071 backend test/subtest cases, three actual PostgreSQL suites,
type/build/lint, browser checks and restored-database candidate/previous/candidate
compatibility passed. All27 other containers and protected records were unchanged;
23 models/48 rules and six inactive video accounts were preserved. Only unused
build cache was removed, releasing326471680 measured bytes; all28 containers,
41 images,272 volumes and15 backups were retained.

See [the feature guide](docs/USER_USAGE_VIEW.md) and
[the release report](docs/UPGRADE_V2202_USAGE_SWITCH_20261110.md).

## Local Global Interface Theme: ms.8

On 2026-11-10, local19090 was updated to `2.20.1-riyue-ms.8-video-local`
(`local/sub-ms:global-theme-20261110-r2`). The original top header layout is
restored. Shared theme tokens, forms, dialogs, tables, navigation, authentication,
public pages and user/admin dashboards use the supplied ice-blue/ink reference.
Compact model-plaza pricing and all billing/timing semantics remain unchanged.
Responsive chart legends wrap by available width; chart colors follow live
theme changes and release their observer on unmount.

641 distinct frontend tests, ESLint, type checking and the production build
passed. Browser review covered61 entrances (52 rendered,9 feature-gated), with
105 initial checks and12 stable final-build checks at four widths. Full backup
restore and current/previous-image compatibility passed. All27 other containers,
protected records,23 models/48 rules and six inactive video accounts remain
unchanged. No production deployment, provider inference or GitHub push occurred.

Unused builder-cache cleanup released651968512 measured bytes. All28 containers,
40 images,272 volumes and13 backups were retained and their protected state was
verified unchanged. See [the global UI report](docs/UI_GLOBAL_THEME_20261110.md)
for scope, image identity, screenshots, acceptance boundaries and disk readings.

## Local Console and Model Plaza: ms.7

On 2026-11-10, local19090 was updated to `2.20.1-riyue-ms.7-video-local`
(`local/sub-ms:console-compact-20261110-r2`). A generated design reference guided
a flatter, more compact console header/sidebar and model plaza. Video models
use one row with resolution prices side by side. Equivalent reference-video
pairs show the ordinary price and a small surcharge marker. Advanced rules,
pricing precision, effective rates and zero prices retain their semantics.

133 frontend tests, ESLint, TypeScript/build, four browser widths, theme/menu/
filter checks, full backup restore and previous-image compatibility passed.
No billing or catalogue writes occurred; all 23 models/48 rules, six inactive
video accounts, financial records and history were preserved. All27 non-target
containers stayed unchanged. Only the expressly authorized design-image calls
used the supplied external API; no real video inference or production service
change occurred.

Unused builder-cache cleanup reclaimed 651976704 measured bytes; all28
containers,38 images,272 volumes and11 backups were retained. See
[the UI release report](docs/UI_CONSOLE_COMPACT_20261110.md) for screenshots,
the image-generation prompt, rollback evidence and exact disk measurements.

## Local Video Candidate: ms.6

On 2026-11-10, local19090 was updated to `2.20.1-riyue-ms.6-video-local`.
The channel editor now inherits parent models and exposes resolution, price,
duration range and an optional reference-video surcharge/multiplier. Complex
legacy conditions remain available without implicit price changes. Model plaza
discloses reference pricing and shows final prices with applicable rates once.

With explicit user approval, only seedance2.5 480p/720p changed from unconditional
1.5x to reference-only 1.5x: USD0.60/s ordinary, USD0.90/s with reference at the
current 1x rate. Other model prices, six paused accounts and history remain
unchanged. No real-provider generation, production deployment or GitHub push.

Focused Go, 288 initial frontend tests, a final176-test subset, type/build,
six final browser scenarios and full restore/current-previous compatibility
passed. All27 other containers were unchanged. Build-cache cleanup released
652271616 measured bytes; every image, container, volume and backup was retained.
See [the specification pricing report](docs/VIDEO_SPEC_PRICING_20261110.md).

## Local Video Candidate: ms.5

On 2026-11-10, only local19090 was updated to `2.20.1-riyue-ms.5-video-local`.
Video price rules are editable in channel pricing and displayed in model plaza,
using the same submitted-model rules as asynchronous video billing. Imported
23 YY2IMG models / 46 rules; six accounts remain inactive and unschedulable.
Legacy group prices remain a fallback, not a second price source for a model
with a configured channel card. Historical task billing snapshots are unchanged.

Focused Go tests, two actual PostgreSQL suites, 246 frontend tests and six
desktop/mobile browser scenarios passed, as did full restore, previous-version
read compatibility and data preservation. Only the local app was replaced;
27 other containers stayed unchanged. Build-cache cleanup increased measured
free space by 489152512 bytes; all images, containers, volumes and backups remain.
See [the channel-pricing release record](docs/VIDEO_CHANNEL_PRICING_20261110.md).

## Local Video Candidate: ms.4

On 2026-11-09, only local19090 was updated to `2.20.1-riyue-ms.4-video-local`.
Reference-video1.5x rules no longer accidentally depend on audio selection;
backend JSON rejects omitted/null prices while preserving explicit free rules.
The user-supplied YY2IMG credential and46 prices for23 models were imported into
six paused local accounts. Its documented1x reference policy remains separate
from other providers'1.5x rules. No paid generation or production work occurred.

154 focused Go events,71 frontend tests,15 synthetic E2E scenarios, actual PG,
desktop/mobile UI, full restore, ms.3/ms.4 compatibility and preservation passed.
Unused build-cache cleanup reclaimed325926912 bytes; all containers/images/data
were retained. See [the release record](docs/VIDEO_REFERENCE_PRICING_20261109.md).
The ms.3 evidence below describes the preceding release, not today's final state.

## Local Video Candidate: ms.3

The working tree adds durable async video tasks and account/group controls,
adapted from the supplied video fork. Three improvement batches were completed
and deployed locally on 2026-11-09 as `2.20.1-riyue-ms.3-video-local`, at
`http://127.0.0.1:19090`. The code remains uncommitted; no production connection,
deployment, real inference, credential use or GitHub push was performed.

See [the integration guide](docs/ASYNC_VIDEO_PORT.md) for migrations338-341,
[provider templates](docs/VIDEO_PROVIDER_TEMPLATES.md) for six explicit protocol
contracts, and [local acceptance](docs/VIDEO_UPGRADE_ACCEPTANCE.md) for exact
image identities, tests, recovery, cleanup and remaining real-provider gates.

The candidate adds strict capabilities/pricing, reference/audio conditions,
independent durable work queues, bounded transfers, audited task operations,
account/storage guards and Wan/MiniMax adapters. It fixes scheduler snapshot
eligibility and replaces mutable account timestamps with connection fingerprints
for admission. All15 synthetic E2E cases passed, along with focused backend/UI,
actual PostgreSQL, restore and old/new read-compatibility checks. Only unused
Docker build cache was removed; all existing local services and data remain.

The released ms.2 behavior below remains the baseline; its no-new-migration
statement applies to that release, not to this local video candidate. ms.2 does
not process the new video queues: drain/reconcile work before rolling back.

## Release Identity

- Application version: `2.20.1-riyue-ms.2`.
- Upstream: `ranxi2001/sub2api v2.20.1` at
  `19555361324e8df0f4723cc564246a43100490a7`.
- Timing reference: `v2.19.4` at
  `7c57360065e6b181fbc0d5eb52cd037e7f437f1e`.
- Scope: usage presentation, HTTP usage TTFT compatibility, and API-key Fast
  billing. This repository publication does not deploy a running service.

## Usage Pages

Both `/usage` and `/admin/usage` share `UsageTable.vue`. The latency column
contains first token and total duration; the performance column contains TPS
and cache percentage. Filters, exports, pagination, column preferences, cache
visibility and administrator-only detailed traces retain their existing controls.
User pages open the same summary layout without fetching privileged traces.

The v2.19.4 color thresholds remain TTFT 10/30/60 seconds and duration
60/180/300 seconds. TPS/cache formulas are unchanged. The table selects persisted
`first_token_ms` and `duration_ms`, not `queue_timing` or `content_timing`.
For the screenshot regression, 876ms and 8.18s remain 876ms and 8.18s even when
queue-inclusive observations are 2.94s and 10.24s. Missing timers stay missing.
The details dialog restores the v2.19.4 nine-summary layout and separately
labels queue-inclusive measurements. No production history is rewritten.

HTTP native and passthrough Responses usage timers restore the v2.19.4 semantic
predicate, or the existing visible-output predicate when selected. This retains
legacy empty-delta/output-item and terminal-event behavior. It does **not** mean
every timer represents the first visible character. Native WS uses the unchanged
shared semantic helper. First-event and typed-semantic diagnostics remain
independent; they do not replace stored usage TTFT. Historical rows are not
rewritten. Framing, safety checks and retry protections remain from v2.20.1.

## API-Key Fast Billing

An ordinary OpenAI API-key account retains an effective outbound `priority` or
`fast` tier when a compatible upstream reports `default`. This is a request-tier
billing policy, **not evidence of actual upstream acceleration**. Operators must
communicate that distinction to their users.

The raw response and `UpstreamResponseServiceTier` are preserved. A mismatch
emits `billing.service_tier_resolved` with requested, observed and billed tiers,
`tier_source=outbound_request`, and `response_tier_non_authoritative=true`.

- Explicit `openai_response_tier_billing_enabled=true` takes precedence.
- Explicit Flex downgrades remain supported.
- Normal or policy-filtered requests are not promoted to Fast.
- Free Fast, custom prices and OAuth behavior are unchanged.
- Only new requests use this policy; historical charges are not recalculated.

## Regression Map

| Contract | Tests |
| --- | --- |
| Legacy HTTP timer and visible-output mode | `backend/internal/service/sub_ms_usage_contract_test.go`, `openai_sse_semantic_ttft_test.go` |
| Fast/default mismatch, response-billing opt-in, audit | `backend/internal/service/sub_ms_usage_contract_test.go`, `service_tier_billing_test.go` |
| Persisted tier and accounting | `backend/internal/service/openai_gateway_record_usage_test.go` |
| Shared layout, colors, permissions and missing metrics | `frontend/src/components/admin/usage/__tests__/`, `frontend/src/views/admin/__tests__/UsageView.spec.ts` |
| Built user/admin pages at four widths | `scripts/verify-usage-ui.cjs` |

## ms.2 Verification

The ms.2 regression suite includes both audience tables, the 876ms screenshot
case, missing values, user-only summary access, and the legacy details layout.
Release-specific raw results are kept in the private operations workspace.

## Original ms.1 Verification

The original release candidate was checked on 2026-11-09:

- 191 focused frontend tests passed; frontend production build/typecheck passed.
- 1,245 passing backend test events in the focused service, OpenAI and
  request-timing run. Counts include subtests, not just top-level tests.
- Expanded tests in the same three packages recorded 24,903 passing events and
  21 skips. Eight environment-related failures (fixture paths, DNS, Python) were
  re-run successfully after fixing the test environment. The initial expanded
  command did not exit cleanly; this is not a claim that all repository tests ran.
- Eight Playwright scenarios covered user/admin pages at 1440/768/390/320px.
  APIs were synthetic and external origins were blocked.
- An isolated actual-image rehearsal covered Responses/Chat, native/passthrough,
  streaming/nonstreaming, Fast/default charges and balance debits, response-tier
  opt-in, user/admin stored timers, revoked keys, mixed versions and rollback.
  No real-user credentials or paid provider requests were used.

This evidence describes a particular release candidate, not every future build
or provider. Local raw reports, deployment credentials and runtime snapshots are
not distributed. Reproducible source-level commands are in
[the build guide](docs/SUB_MS_BUILD.md).

## Compatibility and Packaging

The released ms.2 customization introduced no new database migration. Upgrading from an older upstream
release still applies that upstream's pending migrations. For the audited release
environment, `337_ai_ops_proposal_cancel.sql` was the pending migration; another
environment can have a different pending set. Never assume binary rollback also
rolls back a shared database.

The original deployed binary was built before the public repository commits and
recorded the upstream base as its commit. Repository preparation adds packaging,
portable verification and documentation; it does not replace that deployed image.
New source builds should embed their actual source SHA, version and build date.
The frozen original source archive and runtime evidence are retained privately.
