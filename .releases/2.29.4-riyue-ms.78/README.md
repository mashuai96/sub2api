# Published 2.29.4-riyue-ms.78

Verified on the 9009 writer on December 14, 2026. All 10718 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Integrates upstream v2.29.4 into the full MS.77 source. Preserves the Riyue workspace,
usage timing routes and cached recovery digests. Includes the 409 input parsing
changes, Gemini protocol fixes, persistent probe and discount preview.
Use upstream field reads for truncated input parity and retain cached item digests.
Explicit text parameter types fix discount draft creation on PostgreSQL.
No new migrations. Tested against MS.77 reader and MS.76 writer rollback.
