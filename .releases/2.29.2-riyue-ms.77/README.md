# Published 2.29.2-riyue-ms.77

Verified on the 9010 reader on December 14, 2026. All 10701 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Integrates upstream v2.29.2 into the full MS.76 source. Keeps the per-turn
WebSocket cache read projection alongside the new native search observation.
Includes the GPT-6.3 Codex effort compatibility change. No new migrations.
Tested against the MS.76 writer and MS.75 rollback reader on isolated storage.
