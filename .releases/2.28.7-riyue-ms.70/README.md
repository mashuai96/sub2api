# Published 2.28.7-riyue-ms.70

Verified 9009 release, December 12, 2026. All 10627 source files match
the complete deployment manifest. The manifest fingerprint differs from Git SHA.

Built from published MS.69 and upstream v2.28.7. Removed the top video
documentation shortcut; retained the configured general documentation link.
The official UUID video history uses video_task_history to preserve the
incompatible historical bigint video_tasks table and all existing data.
Four migrations were tested with the prior writer and MS.68 reader.
Runtime security.response_headers on 9009 is enabled with additional_allowed
apim-request-id and x-ms-region. Live configuration and secrets are excluded.
No traffic routing or 9010 deployment changes.
