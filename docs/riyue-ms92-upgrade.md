# Sub MS.92: official v2.32.1 with MS.91 customizations

Base release: MS.91 (`9380445b771dcd6702f96b6b45b7487e9570eed7`) in sub_ms_3.
Upstream: ranxi2001/sub2api v2.32.1 (`eff6ae3491a16ae238d6d700174d52a517e15239`).
Publication parent: `0c3a8c29e01f233842b9b5d0971f2f9aa97777fe`; preserve its release archives.

Preserve every MS.91 selected feature and exact historical migration compatibility:
account cache-read policy, exemption list, small-input routing, customer usage/fee
projection and original account procurement, native adapters and compaction.

Merge upstream additions without reintroducing the previous full MS.90 UI overlay.
For upstream audio/image token detail, normalize cached audio with the same frozen
customer sample and per-turn sums as text/image; keep original account evidence.
Native Gemini modality detail now matches settlement rather than an independent
proportional approximation. Unknown image/cache intersection continues to reject
independent media pricing without guessing.

Preserve the existing load-balancer maintenance protocol across upstream's new
supervisor: SIGUSR1 on PID 1 refreshes the active and draining workers' local
maintenance marker; an initializing worker refreshes on READY. It does not
trigger a blue-green reload or replace a healthy worker.

Target is the live-verified idle 9010 slot. Keep 9009, ACX, ACC and all routing
unchanged; maintain the target background-reader settings. Validate a restored
current database through new migrations, new/old simultaneous readers and old
startup/rollback, with no provider calls or customer replay.
