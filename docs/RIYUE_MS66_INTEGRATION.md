# Riyue MS.66 integration

Based on the complete published Riyue MS.65 source and official Sub2API
v2.28.2 (9864bcb32f463f860998e27569c8fad901f3cef0). The release target is the
9009 slot; the 9010 peer and existing routes remain independently managed.

## Upstream rejection and refusal contract

The supplied `UPSTREAM_REJECTION_CONTRACT.zh-CN.md` describes the upstream
contract. Structured `error.reason` takes precedence over error prose on
Messages, Chat Completions and Responses, including errors after SSE heartbeats.
Request-scoped rejection preserves the reason, code, and safe client-facing
message without automatic account rotation, replay, or account-health penalties.
`audit_unavailable` retains Retry-After; it does not create automatic POST replay
permission. Authentication and unclassified failures retain their existing rules.

Model refusal remains HTTP 200, preserves partial output and the protocol's
refusal terminal. Converters map refusal/content_filter to Responses incomplete
and emit one response.incomplete terminal. Native Anthropic stop_details is
preserved. Claude Code payload passthrough preserves original identity headers,
metadata and attribution. It does not invent a client identity.

X-Sub2-Probe-Guard headers and transport trailers identify synthetic probes.
Their normal zero-usage response is returned without billing or health scoring.
Transport trailers are observed after EOF through a synchronized copy; no
unbounded read is added. This release does not globally rewrite monitor settings
or introduce content blacklists or new punishments.

## Video replacement and mixed-slot compatibility

Retire the custom asynchronous video task APIs, workers, provider adapters,
custom pricing controls and video-only pages. Use official video endpoints,
providers and media-generation administration. Preserve all historical SQL
migrations, video task records, historical usage metadata and legacy group/cache
fields required by the unchanged peer. The retired worker is not started and
the shared scheduler projection does not advertise legacy video admission.

Retain the published Riyue workspace/admin layout, image task/content access,
playground key and model selection, catalogue notifications, billing extensions,
context ownership and no-replay protections. Official heartbeat and history
improvements use the shared HTTP/WS bootstrap normalizer. Only validated bootstrap
envelopes are projected into user context; arbitrary missing call IDs remain errors.

The legacy usage TTFT metric remains distinct from semantic/reasoning/tool timing.
Official steady-stream scanning optimizations and dashboard request cancellation
and caching are integrated without replacing the accepted Riyue page layout.

## Release evidence

The exact source manifest, test receipts, isolated PostgreSQL/Redis migration
and rollback evidence, production health checks, and GitHub publication commit
are recorded by the release workflow. The source fingerprint is separate from
the Git commit SHA. No paid inference is required for these fixtures.

The final stable delta includes OKX UID payment and optional agent resale.
Agent resale remains disabled by default. No provider or pricing configuration
is enabled by deployment; mixed-slot fixtures verify additive schema compatibility.
