# Published 2.29.5-riyue-ms.81

Verified on the 9010 reader on December 15, 2026. All 10751 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Based on the complete MS.80 source. Add opt-in HTTP Responses recovery for
an exact not-started 409 on readable messages, including automatic passthrough.
Isolate cached ciphertext SHA-256 digests by group, account, key and explicit
client session. No new migrations. Tested with the MS.80 writer and MS.79 rollback.
