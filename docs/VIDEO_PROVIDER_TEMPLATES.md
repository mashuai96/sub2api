# Video Provider Templates

These templates describe implemented contracts, not live provider certification.
The 2026-11-09 local release uses synthetic upstreams only. Confirm the actual
model entitlement, regional endpoint, supported inputs and price with each vendor
before connecting a paid account. Do not use example prices as vendor quotations.

## Common Setup

1. Create a platform group with an explicit video price, currency USD. A blank
   price is unsupported, not free; an explicit `0` is free.
2. Create an API-key account and select its video protocol. Use the provider's
   base URL, credential and optional proxy. Bind the account to the group.
3. Configure model capability profiles to narrow the allowed models/parameters.
4. Configure private S3-compatible storage and verify signed downloads.
5. Submit through `POST /v1/videos/tasks`, retain the returned ID, and poll the
   returned path. Use a unique `Idempotency-Key` for each intended generation.

The first matching pricing rule wins. Rule conditions use the public model,
resolution, quality, duration, input mode, reference-video presence and explicit
audio choice. Prices and multipliers are frozen at submission. Missing prices or
an actual charge greater than the reservation require review, not silent debit.

## Supported Contracts

| Protocol | Account Platform | Implemented Contract | Boundary |
| --- | --- | --- | --- |
| `seedance_ark` | OpenAI API key | Ark content-generation tasks, text/images/reference video/audio | Model entitlement and profiles must match the vendor |
| `wan_video` | OpenAI API key | DashScope `wan2.7-t2v` | 720P/1080P, 2-15 seconds; no image inputs |
| `minimax_video` | OpenAI API key | `MiniMax-Hailuo-2.3` submit/query/file retrieval | 1080P/6 seconds, text or first frame; no 768P billing alias |
| `openai_video` | OpenAI API key | JSON aggregation gateways with `/v1/videos` | Not the official multipart upstream adapter |
| `json_video` | OpenAI API key | Declarative JSON mapping | No implicit SDK signing, callback-only jobs or arbitrary scripts |
| `grok_video` | Grok | Existing xAI async generation/status contract | Use a Grok group/account, not an OpenAI account |

Native model names can be exposed through account model mappings. The native
adapter validates the mapped model, while billing uses the user's model name.
This release does not claim universal support for every domestic video model.

## Capability Examples

Wan profile, in the account's model capability JSON field:

```json
[
  {
    "model": "wan2.7-t2v",
    "min_duration": 2,
    "max_duration": 15,
    "default_duration": 5,
    "resolutions": ["720p", "1080p"],
    "fields": ["model", "prompt", "duration", "resolution", "aspect_ratio", "negative_prompt", "seed", "generate_audio"]
  }
]
```

MiniMax profile:

```json
[
  {
    "model": "MiniMax-Hailuo-2.3",
    "durations": [6],
    "default_duration": 6,
    "resolutions": ["1080p"],
    "fields": ["model", "prompt", "duration", "resolution", "image"]
  }
]
```

Profiles restrict a protocol; they cannot add unsupported fields or dimensions.
For a gateway advertising Seedance 2.0/2.5, first identify whether it actually
implements Ark, JSON OpenAI-shaped, or a different job API. A model name alone
does not select the correct wire protocol.

## JSON Gateway Template

```json
{
  "submit_path": "/jobs",
  "query_path": "/jobs/{id}",
  "task_id_path": "id",
  "status_path": "status",
  "url_path": "output.url",
  "duration_path": "output.duration",
  "resolution_path": "output.resolution",
  "statuses": {
    "PENDING": "processing",
    "DONE": "succeeded",
    "ERROR": "failed"
  },
  "fields": {
    "model": "model",
    "prompt": "input.prompt",
    "duration": "parameters.duration",
    "resolution": "parameters.resolution",
    "reference_videos": "input.reference_videos",
    "generate_audio": "parameters.generate_audio"
  },
  "min_duration": 1,
  "max_duration": 15,
  "default_duration": 5
}
```

Paths stay relative to the account base URL. Fields omitted from an explicit
mapping are rejected if supplied. Authentication defaults to Bearer; use the
adapter's header/prefix fields only when the provider documents another scheme.

Example **operator-defined**, not vendor-quoted, pricing rule:

```json
[
  {
    "model": "my-video-model",
    "mode": "per_second",
    "resolution": "720p",
    "unit_price": 0.1,
    "has_reference_video": true,
    "price_multiplier": 1.5
  }
]
```

Put this rule before a matching general rule. Leave `generate_audio` unset:
reference-video pricing applies with audio on, off or omitted. It multiplies
the base price by1.5 once, not once per uploaded video. Images alone do not
trigger it. Configure each model/resolution's base price explicitly; missing
or null `unit_price` is rejected, while an explicit0 remains free.

## Operations And Recovery

- `/admin/video-tasks` exposes stage, owner/account IDs, reservation, actual cost,
  retry time and an audited operations dialog. Prompts and credentials are omitted.
- Polling, file transfer and settlement have separate worker pools (4/2/2).
  Consecutive errors back off from 10 seconds to 5 minutes. Eight transfer or
  settlement failures require review; polling remains bounded by task expiry.
- An indeterminate submission is never submitted a second time automatically.
  Reconcile against the vendor and attach the exact provider task ID, or resolve
  without charging the user and accept any upstream expense as operator cost.
- Retry schedules work; it does not submit a new generation. A task in settlement
  cannot be refunded through the review action while a debit may be committing.
- Credentials, proxy and account deletion are guarded while tasks are active.
  Storage settings cannot be changed while tasks or retained objects depend on
  them. Runtime environment/config-file changes still require an operator drain.
- Changing backup S3 settings is conservatively guarded as well. If an existing
  deployment does not share backup and video storage, review that operational
  restriction before rollout; it does not alter already stored backup data.
- Downloads are bounded at 200 MiB and streamed through a temporary file rather
  than held entirely in memory. Results use private signed storage URLs.
- Upstream deletion, cancellation, retries after partial provider acceptance and
  refunds of already charged output are not inferred from HTTP status alone.

## Contract References

Primary documentation reviewed for adapter implementation:

```text
https://www.volcengine.com/docs/82379/1520757
https://help.aliyun.com/zh/model-studio/text-to-video-api-reference
https://platform.minimax.io/docs/api-reference/video-generation-t2v
https://platform.minimax.io/docs/api-reference/video-generation-query
```

Re-check vendor changes and perform a separately authorized, budgeted real call
before treating these templates as production acceptance evidence.
