# Published 2.29.5-riyue-ms.85

Verified on the 9010 reader on December 16, 2026. All 10759 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Based on the complete MS.84 writer. Preserve the response, tool and billing guards.
Scope trusted history to explicit conversations, models, authenticated users,
groups and desktop threads. Preserve progress negotiation for legacy headers
and only request missing information when no automatic continuation is safe.
No new schema. Rollback tested with MS.83 and the MS.84 writer.
