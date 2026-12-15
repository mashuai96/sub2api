# Published 2.29.5-riyue-ms.79

Verified on the 9010 reader on December 15, 2026. All 10747 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Integrates upstream v2.29.5 into the full MS.78 source. Retains the local workspace, HTTP/WS delivery, media ownership, timing and cost accounting.
Includes migrations 420/421, global discount rules (default off), native media,
OAuth apps and mobile account picker. Background discount refresh obeys the node's
background jobs setting. The MS.78 writer and MS.77 reader rollback were tested
on the upgraded isolated schema. No runtime data or credentials included.
