# Published 2.28.4-riyue-ms.69

Verified 9009 release, December 10, 2026. All 10477 source files match
the complete deployment manifest. The manifest fingerprint differs from Git SHA.

Built on complete published MS.68. Compact rounded table sort chevrons now
keep explicit component dimensions, unaffected by customer shell SVG styling.
Active direction, sorting behavior, persistence, server ordering, mobile
controls and aria-sort are retained. Both customer and admin tables benefit.

Related existing frontend tests, types and build passed. Local browser checks
verified dimensions, themes and real server ascending/descending order using
synthetic data. Candidate writer coexists with MS.68 reader, and rollback to
MS.67 was exercised with isolated data. No new migrations. Production health,
embedded assets, unchanged configuration, routes, PG/Redis TLS were verified.
The recent MS.68/MS.67 fully restored backup checkpoints remain retained and
their bytes were rechecked. No new full backup or paid inference was performed.

Runtime fallback resources are inherited unchanged from the previous writer.
No customer data, credentials, dependencies or disposable binaries are included.
Shared staging and working tree remain unchanged. 9010 is not deployed by this
release. Full published MS.68 backend and user-console customizations remain.
