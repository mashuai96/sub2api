# Independent maintenance console routing

The maintenance console is a separate service. Its `/ops-console/` prefix must
reach the internal companion-service dispatcher even when the main Sub upstream
is switched between deployment slots. Otherwise Sub's SPA fallback returns its
normal anti-framing headers, and the administrator menu displays a refused-frame
error instead of the console.

Use SafeLine's native **forwarding rules** on the site used by the outer
`/ops-console/` proxy. Apply `ops-console-forwarding.example.json` through the
installed management UI or its authenticated `POST /api/open/site/{id}/forwarding_rules`
endpoint. Replace `INTERNAL_DISPATCHER` with the verified internal dispatcher
address; do not append a replacement path to the upstream URL. The dispatcher
already sends this prefix to the console and preserves the existing request-body
limit and identity-header handling.

Keep the site's default Sub upstream, inspection policies and administrator
authentication unchanged. Do not remove Sub's `X-Frame-Options` or CSP headers,
forward login tokens in the URL, edit generated SafeLine files, or insert a
`location` block through the custom-directive API. The latter is explicitly
rejected by the installed SafeLine version.

Before applying, snapshot the existing rules and container/configuration identities.
Validate the candidate proxy syntax in a disposable container using the exact WAF
image with no network or production mounts. Use the native forwarding-rule API
to persist and publish the rule. Verify `is_enabled` and `runtime_enabled`, and
check worker identities and temporary-directory ownership before and after.

Acceptance checks:

- Both trusted site origins return the console bootstrap and JavaScript, HTTP 200.
- Anonymous data access and invalid login remain HTTP 401; foreign-origin login
  remains HTTP 403. Only trusted parent origins may frame the console.
- A fresh anonymous browser embeds the real HTTPS bootstrap without frame errors.
  This checks rendering, not a real administrator's data session.
- Both Sub slots remain ready, and a bounded body larger than the body buffer
  with invalid credentials reaches application authentication without inference.
- Removing only the new generated forwarding upstream and location reproduces
  the exact pre-change site configuration hash.

Rollback deletes only the newly created native forwarding rule after confirming
its ID, prefix and target still match the recorded change. No Sub redeployment
or main traffic cutover is required.

The December 23, 2026 repair passed these checks with MS.92 on 9010 and MS.91 on
9009. Application source remains the complete MS.92 tree already published at
`e976eb1843fb05beba5239376401d86d65507518`; this change adds deployment guidance
and a credential-free configuration template only. Actual production settings,
backups and verification receipts remain in the operator's private release report.
