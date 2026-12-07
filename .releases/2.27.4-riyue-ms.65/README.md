# Published source: 2.27.4-riyue-ms.65

Deployed and independently verified on the 9010 slot on 2026-12-07.
The main traffic route and the 9009 peer were preserved.

This commit contains all 10,409 files from the complete published source
snapshot. The source-manifest revision is a content fingerprint, not a Git
commit. Every listed file is stored byte-for-byte as deployed, including the
local libpq patch required by backend/go.mod.

Changes retain the complete prior rc6 release, integrate upstream v2.27.4,
restore the image-model selector, and add owner/API-key-bound reads of stored
image content with bounded downloads. Existing billing, context ownership and
no-replay protections remain. The expired original image task was not
regenerated. No real paid inference was used for validation.

Validation: 55,042 unique passing backend test events after five explicitly
reconciled test/route-policy fixes; 691 targeted race events; frontend full run
7,492 passing events plus a fresh 61-case affected-suite repair run. Original
failed receipts remain in the local release report. Six browser widths, image
preview and exact-byte download, actual PG/Redis migration, old/new rollback,
and 323 deployed frontend resource hashes passed. External-environment skips
are not counted as passes.

Only this release note, the manifest and root AGENTS.md are publication
metadata beyond the exact runtime-source snapshot. Runtime data, real
credentials, logs, node_modules and generated build output are excluded.
The two libpq test private keys are byte-identical upstream v1.10.9 fixtures;
they are never deployment credentials.
