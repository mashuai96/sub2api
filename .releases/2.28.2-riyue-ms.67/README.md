# Published 2.28.2-riyue-ms.67

Deployed and independently verified on the 9009 slot on 2026-12-10.
This commit includes all 10447 files in the verified source manifest.
The manifest fingerprint is distinct from this Git commit ID.

Adds group-scoped upstream response guidance settings and HTTP/SSE event
monitoring to the complete published MS.66 baseline, already on v2.28.2.
Official releases were checked again before deployment; no newer stable
version was found. Existing customizations, official video, model prices,
identity/context ownership, image access and billing remain preserved.

The administrator selects all or specific entrance group IDs. Scope controls
optional error.handling advice and metadata event collection. Global refusal
truth, no replay and synthetic-probe billing protections remain independent.
Collection is bounded and excludes prompts, response text and credentials.
The only new migration is 413_upstream_response_events.sql.

Validation includes targeted backend/race/frontend tests, production builds,
actual PostgreSQL/Redis upgrade, unchanged MS.65 reader coexistence, MS.66
rollback and MS.67 restart, authenticated HTTP and real browser fixtures,
and deployed health/assets/configuration checks. No paid inference occurred.
9010, other services, routes/WAF, business settings and DB/Redis configuration
were preserved. Monitoring covers HTTP/SSE, not WebSocket; no backfill.

Runtime pricing assets are inherited byte-for-byte from the verified prior
9009 base image and recorded separately in runtime provenance. Source fixtures
and dependency patches are included. Live secrets, runtime data, dependencies
and disposable build output are excluded. Shared dirty work and staging
were preserved. Historical release metadata is retained.
