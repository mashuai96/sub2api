# Retired External Risk Engine

The 9009 candidate removes the external VM2 engine, its rule assets, admin UI,
selection/proxy endpoints, runtime client and HTTP/WebSocket hooks. The previously
disconnected custom layered engine and its imported rules are removed too.

Original content moderation, prompt auditing, safety injection, IP auditing,
evidence capture and their existing sanctions/whitelists remain controlled by
their existing settings. Upstream structured risk errors retain their existing
passthrough behavior. No detector is newly enabled and no business data is reset.

The new binary never reads the retired engine-selection setting or environment
variables. Applied SQL migrations are unchanged. The shared selection record
and the companion used by protected 9010 remain until that slot is separately
retired; deleting them during a 9009-only release would affect another deployment.

Historical source and release receipts are retained outside this active source
tree for rollback. See the workspace's dated 9009 release report for verification
and deployment results; this source note alone is not evidence of publication.
