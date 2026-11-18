# Upstream 2.21.5 Incremental Merge

Upstream v2.21.5 was published at 2026-11-15 18:52:14 UTC while the preceding
v2.21.4 candidate was undergoing full-backup restoration. Neither candidate had
been deployed. This source applies the 152-path increment at commit
`b9feadf7dd6228a4117e360821d9994b7cc54897` to the verified v2.21.4 custom source.

The release preserves the custom usage layouts, timing, billing, video adapters,
HTTP preparation and extraction-risk controls. It incorporates upstream HTTP/WS
recovery checks, immutable Free Fast display prices, retirement of balance
forecast scanning and the default-hidden QQ sidebar entry. Existing preferences
are retained except the explicit one-time QQ hidden-item addition in migration 380.
New recovery options retain their defaults.

Migration 381 preserves the display-only CustomerCostDetails snapshot when an
old peer writes a newer durable event. It retains the existing platform/cache
protections and does not execute billing or rewrite historical prices. Older
events without snapshots remain unknown. Shared-instance operation is checked
with the actual old image and a zero-charge synthetic event on an isolated copy.

The complete production backup and restored dataset from the preceding candidate
are retained. Incremental validation checks that data against the critical tables
independently restored from the same full archive, applies only the expected QQ
preference transition, then checks new/peer/old/new startup and metadata delivery.
The release directory retains its initial v2214-ms39 name; image, manifest and
deployment receipts identify the actual v2.21.5-ms.40 release.

Only 9009 is an authorized production target. 9010, WAF and ingress routes remain
unchanged. Local mock verification does not invoke paid upstreams. Production
deployment and cleanup evidence is recorded in the workspace operations report.
