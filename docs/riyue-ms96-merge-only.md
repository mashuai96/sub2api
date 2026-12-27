# Sub MS.96-r2 / official v2.32.6

Final scope follows the user correction: merge official updates and retain the complete published MS.95 fixed customizations. The December27 error-optimization plan is withdrawn.

No new error mapping/provenance UI, balance retry/cooldown, payment poll backoff, log warning changes, SSE short-write changes or background-job switch behavior from that plan is included. Previous fixed custom behavior and official updates are retained.

Shared-state adaptations preserve existing subsite authorization and legacy settlement whileMS94 still runs. Migration455 is deferred with original SQL/checksum; new wallet mutation entrypoints wait for a coordinated upgrade. These are compatibility boundaries, not error-plan features.

Published to9010 only. Traffic and9009 are unchanged. Final image and complete source are bound by .releases/2.32.6-riyue-ms.96-r2 manifests. Strict MS95-schema96 rollback has been exercised with shared PostgreSQL/Redis and real embedded frontend routes.

Frontend8030 tests; backend full unit/race/lifecycle/schema and SQL/Redis integration results are in verification.json. No paid inference or client replay.
