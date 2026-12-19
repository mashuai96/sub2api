# Upstream replica 9007 — 2.30.2-shared.1

This is an isolated source snapshot, not a replacement of the customized root service.
Published upstream tag v2.30.2 (ranxi2001/sub2api @ 70fbbaf08dc927d82e28d7051879ec4f09596e15) plus the listed shared database adaptations. Verified on 2026-12-19 in an isolated schema-only fixture, including restart and peer compatibility, then on port 9007. Traffic was not switched.

The source directory contains 10508 source files. Generated web assets are recorded separately by SHA-256. Build from source with the checked-in frontend lockfile then compile with the command in source-manifest.json. Never run the upstream bootstrap or migration suite against the live database. The additive DDL in deploy/shared-follower/install.sql was applied once by the operator; it is not a startup script. Keep existing job ownership. Roll back by stopping this extra replica; retain shared records and extension fields.
