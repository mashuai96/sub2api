# Published 2.28.4-riyue-ms.68

Verified release on 9010, December 10, 2026. All 10476 source files match
the deployment manifest. The manifest fingerprint differs from the Git commit.

Customer pages now use the available desktop width, consistent readable
light/dark controls and dialogs, compact tables and mobile cards. API key use
and editing remain directly accessible; a keyboard-operated More menu retains
configuration, import, status and deletion. Original navigation, header tools,
group selection, billing and permissions are preserved.

Integrates official v2.28.4 into the complete published MS.67 baseline, retaining
all prior customizations. Includes upstream image terminal failure reporting,
balance recovery and opt-in pool error protection. No new migrations relative
to MS.67. The existing MS.67 writer remains on 9009; 9010 retains its reader role.
Pool protection remains off by default and cross-node enforcement is not claimed
while the writer is on the older release. No business configuration was enabled.

Validation includes frontend interactions/types/build, backend and race tests,
isolated PostgreSQL/Redis regressions, customer browser checks across screen
sizes and themes, exact asset verification, writer coexistence and rollback to
the previous 9010 binary. Full backups were independently restored. No paid
inference or customer credential replay occurred. Traffic routes were not changed.

Fallback runtime pricing resources are inherited byte-for-byte from the verified
MS.67 base and recorded separately from source resources. Credentials, customer
data, dependency caches and disposable build products are excluded. Shared
working tree and staging, and historical release provenance, are retained.
