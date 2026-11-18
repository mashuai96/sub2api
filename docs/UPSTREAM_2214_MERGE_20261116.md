# Upstream 2.21.4 Merge

This release merges ranxi2001/sub2api v2.21.4
(`0e8e97aa23afd8e88a61ea64a84a8fb84f1bfdc6`) into the verified
9009 ms.38 source (`6e114c2c9b9e4e7bd9f7859ca162b08dfa383642`).
The previous upstream baseline is v2.21.1
(`11f250894eab310cbd4508946c44c9e2a3a2eb48`).

## Preserved Customizations

- Classic 2.19.4 and current usage views, administrator-controlled user preference
  with system fallback, separate latency/performance columns and existing timing colors.
- API-key Fast billing, cache-read billing policies and customer exemptions.
- Video model/provider adapters, configurable field translation, channel pricing,
  reference-video multipliers, dynamic documentation and model catalog.
- The complete twenty-file ms.36 Canvas multipart and boolean compatibility patch.
- HTTP request preparation instrumentation and bounded metadata rewriting.
- Extraction-risk observation, cross-key user limits, isolated-account routing,
  original-group billing, exemptions, per-turn WebSocket admission and manual release.

Upstream changes are merged into the deployed source, not obtained by discarding
local edits. Ent and Wire output is regenerated from the combined schemas/providers.
Unpublished working-tree changes remain local and are excluded from the release.

## Shared Database Compatibility

The 35 upstream SQL migrations are additive to the existing migration history.
Previously applied files keep their checksums. Migration 379 extends the existing
durable-usage metadata trigger to preserve a newer platform snapshot when an older
9009/9010 peer writes the record. It retains all existing cache-audit and TTL
checks, rejects conflicting snapshots and does not execute financial commands.

Old events without a platform remain unknown; this upgrade does not reconstruct
or rewrite historical provider identity. New supplier, community and coupon
features retain upstream opt-in defaults. Existing settings are preserved.

## Verification and Rollout

Tests use disposable PostgreSQL/Redis, synthetic upstreams and local 19090.
No paid inference, customer OAuth login or production traffic generation is used.
The release controller verifies the exact image/source hashes, customer data
fingerprints, a full restored production backup and old/new/peer startup.
An actual old peer consumes a synthetic zero-charge event in the isolated restore.

The authorized production target is 9009 only. Do not change 9010, WAF, public
routing or shared account/pricing settings. Recheck live routing at deployment:
the latest read-only audit routes the public API through 18080/9010, while
18079 serves 9009. Deploying 9009 alone does not move that traffic.

After deployment, retain rollback artifacts and the latest two verified backups.
Cleanup is limited to explicitly reviewed scratch data and unused builder cache.
Actual deployment identity, validation results, cleanup bytes and limitations are
recorded in `ops/SUB_MS_UPSTREAM_2214_9009_RELEASE_20261116.md` at the workspace root.
