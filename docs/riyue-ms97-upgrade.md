# Sub MS97 / official v2.33.1

Merge the latest formal upstream release into the complete published MS96-r2 baseline. Keep the fixed cache adjustment, original upstream account procurement accounting, small-input policy, UI controls and shared-state compatibility changes. The previously withdrawn custom error-optimization plan is not reintroduced.

The two WebSocket test helper functions moved into a local test-only file after upstream removed their old test file. No production behavior was changed for that correction.

Only idle port9009 is replaced. Port9010, routing, WAF, database/Redis addresses, prices, accounts, and deployment runtime roles remain under the current operator configuration. New SQL is additive or widens an existing image constraint; previously deferred398/399/400/455 remain deferred.

A full database/Redis/configuration backup was restored into an egress-isolated fixture. Actual candidate, published MS96 peer, and MS96-schema97 rollback exercised simultaneous writes during migration, strict startup,40/41 auth-cache handoffs, metadata roundtrips and rollback. Empty api_formats preserves existing access. Configure new nonempty restrictions only when all traffic-serving peers understand them.

The original9010 image lacks the six new migration files and must not be directly restarted against the newer journal. The verified MS96-schema97 image preserves the complete MS96 application and embeds only those exact SQL files. No production database restore is part of application rollback.

Open WebUI workbench assets are included and pinned to the source commit in build.json. The production WEB_CHAT_ENABLED setting is preserved; isolated fixtures verify both default-off and explicit opt-in. All third-party notices/licenses remain included.

Complete source and exact image provenance are in .releases/2.33.1-riyue-ms.97/. Test results are recorded rather than inferred; no real paid request or customer replay was used.
