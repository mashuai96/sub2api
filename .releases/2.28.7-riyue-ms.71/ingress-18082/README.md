# Sub MS independent readyz ingress

This optional HAProxy service listens only on `127.0.0.1:18082` on the Docker host.
The existing outer Nginx `subapi` upstream remains under operator control. When
selecting this entry, replace the active `server 127.0.0.1:18081 weight=1;` line
with `server 127.0.0.1:18082 weight=1;`. Do not leave both active. Restore the
original line to opt out. Never point the inner WAF back at this listener.

Business and readiness requests use the existing WAF paths: primary 18081 to
9010, backup 18079 through 18080 to 9009. Both require HTTP 200 and the Sub
ready marker. Two failed checks take a path out, three successes restore it.
This selects new requests only; in-flight requests are not migrated or retried.
Both unavailable returns HTTP 503. The observer and manual drain controls are
independent. This does not promote the scheduler writer or protect against a
shared host, storage or WAF outage. No public listener or stats page is added.

The Compose file pins the approved local Linux amd64 image digest. Install the
two config files together, validate with `docker compose config --quiet` and
the pinned HAProxy binary in an isolated container, then use `docker compose
up -d --pull never --no-build ingress`. Check both server rows via the local
read-only stats socket and confirm the route before operator cutover. Do not
stop this service while the outer proxy still points to it.
