Official ranxi2001/sub2api v2.30.2 on 9007

The source subtree is the unmodified upstream Git tree, including all build inputs. No local rebuild. The running Linux amd64 executable matches the official release asset. Environment, deployment notes and database-side compatibility are separate from upstream code. No production data or secrets are included.

Use the unmodified official image, full runtime, reader scheduler and validate-only migrations. PGOPTIONS sets search_path=official9007,upstream9007,public. A dedicated upstream migration baseline from a clean -migrate-only initialization and a writable video history alias coexist with the public MS migration journal. The relay, account, user, auth and billing tables remain shared. Never run destructive upstream migrations against the MS schema. No replacement of existing global owners or traffic routes.
