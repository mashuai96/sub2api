# Compose observer for Sub MS

This optional host service implements the existing administrator panel's read-only
Unix socket protocol for two fixed, local Compose slots. It is independent from
the SSH/systemd binary updater. It never changes a route, image, account or data.

The root-owned installation directory is `/var/lib/subms-lb-observe` (0700).
Place `compose_observer.py` there and install `subms-lb-observe.service` as a
system unit. Create `socket/` as root:1000 (0750) inside the private directory.
Mount just that subdirectory read-only into the application at `/run/subms-lb`;
set `SUB2API_LB_SOCKET=/run/subms-lb/controller.sock`. The socket is 0660,
root:1000. The HTTP worker drops to nobody before the first sample. No Docker
socket or host credentials are mounted into the application. The service needs
the specific host inventory, UID mapping, Docker CLI and database names in the
sampler; review them before adapting to another deployment.

Active handlers are read from `/health`, readiness from `/readyz`. The host's
shared PostgreSQL and Redis checks are repeated on both cards, not independent
per-container dependency latency measurements. Recent request counts come from
a bounded 60-second completion-log window (10,000 lines or 8 MiB), not billing.
CPU and container network rates require two samples. The host only probes fixed
loopback ports, so it does not claim cross-node TCP or external readiness routing.
Samples older than 60 seconds are stale. Refresh is coalesced to at most once
per five seconds. No task endpoints are accepted. The normal Sub MS release
workflow remains responsible for upgrades; revert the application mount and
environment together with the image before retiring the observer.
