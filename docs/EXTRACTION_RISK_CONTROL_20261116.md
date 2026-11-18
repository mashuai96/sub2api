# Extraction Risk Control: ms.38

This is the implemented first release, replacing the broader proposal in
`EXTRACTION_RISK_CONTROL_PLAN_20261115.md`. Release verification and production
status are recorded separately in the operations release report.
The build combines the verified ms.37 pre-forward improvements with the complete
twenty-file ms.36 Canvas/video patch already running on 9009, then adds the scoped
extraction-control changes. Unrelated working-tree edits are not packaged.

## Administrator Controls

Open Security / 防蒸馏 at `/admin/extraction-risk`.

- Off: no evidence evaluation or admission restriction from this module.
- Observe (initial production setting): collect bounded evidence; do not restrict
  customers or change their routing.
- Enforce: evaluate the saved policy and enforce baseline budgets and matched
  user actions. All keys of the authenticated user share the selected limits.
- Choose exact OpenAI model IDs and source groups; an empty group list means all
  supported OpenAI text groups. Video, image-only and other platform groups are
  outside this release's automatic extraction control.
- Choose one matched action: record, limit, isolate, isolate plus limit, or reject.
  This release does not implement an automatic multi-stage escalation ladder.
- Configure rolling RPM, concurrency, daily request/output budgets, expiring user
  exemptions, and the time at which an existing action requires administrator review.

Save-time revision checks prevent an older editor from overwriting a newer policy.
Saving a policy also invalidates old detection candidates. Manual release removes
only this module's user action and suppresses automatic reapplication for one hour.
An action reaching its review time remains restricted until explicitly released;
waiting alone does not restore access to the protected account pool.

## Evidence

The initial observation thresholds are 150 successful generations in five minutes
or 450 in fifteen, at least 60 distinct eligible tasks, an 80% template cluster,
and supporting dataset-pattern or output-band evidence. Two qualifying evaluations
at least 30 seconds apart are required. These are calibration settings, not a
validated probability that a customer is training another model.

Only bounded current-task features and hashes are retained in the fifteen-minute
Redis sample window. System/developer boilerplate, replayed conversation history
and tool results are excluded. Exact task retries are deduplicated for structural
evidence. Zero cache, claimed client identity, missing session IDs or short answers
alone cannot trigger an action. Original provider usage feeds the detector.

Evidence does not establish that a customer's activity caused provider-side model
quality to change. Low-rate collection and collection split across unrelated users
may evade detection. No answer poisoning, invented cache usage or paid classifier
is used.

## Request Handling

PostgreSQL stores policy, action, audit and admission reservations. User-level
transaction locks coordinate budgets across upgraded instances; Redis only holds
bounded evidence. Each native WebSocket generation turn receives fresh admission.
Policy and target membership are rechecked after waits at the physical send boundary.
Already dispatched streams finish on their admitted route.

Isolation keeps the permanent API-key binding, original group pricing and original
subscription. A target account cannot add its user multiplier, cache rewrite or
response-tier upgrade. Requested Fast remains billable as Fast. Existing official
long-context rules still depend on the actual upstream credential; isolation is
not a guarantee that every account-dependent price matches a hypothetical source
account. Administrators must use compatible pricing when selecting a target.

The target must be an active compatible OpenAI group with local accounts separate
from every protected group and no fallback. Administrators additionally confirm
that a remote gateway does not secretly reuse the protected upstream pool.
Target outage returns 503 and never falls back to the protected group. A previous
response ID, encrypted state or incomplete/tool-only continuation is rejected with
409 when safe cross-account reconstruction is unavailable. An established WS
connection whose route must change requires reconnection.

Limits return 429 and Retry-After before a stream starts, or a supported structured
WS/SSE error when headers are already committed. They are not disguised as 502.
Existing task status, usage and model-list reads remain available.

## Operations And Limits

The initial release is scoped to 9009. Sharing PostgreSQL and Redis does not make
an older 9010 binary enforce this feature. Coverage follows the actual ingress
route and must be checked before enabling enforcement.

Unknown output size uses a configured conservative reservation. Actual completed
usage reconciles it. A model exceeding its declared ceiling or missing final usage
can prevent an exact hard output-token bound. An application crash can leave an
unfinished reservation; it is deliberately not released merely because it is old.
An operator must confirm the request is no longer running, inspect any usage/billing
evidence and retain unknown output before reconciling that reservation. This release
has no automatic crash reconciliation or dedicated reconciliation UI.

Admission and audit rows are durable and have no automatic deletion job in this
release. Monitor their growth; future retention work must preserve unsettled
reservations, live actions and required audit evidence. Existing customer history,
balances, keys, recharge and redemption records are not modified by the migration.

Local acceptance uses internal synthetic upstreams only, including automatic
two-window detection, cross-key RPM/concurrency, isolation billing and outage,
unsafe-continuation refusal, exemption/release and multi-turn native WebSockets.
This does not establish a real-world false-positive rate, provider quality recovery
or production performance under sustained load.
