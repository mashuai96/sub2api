# Shared account guard for Sub2API 2.30.2 (9006 and 9007)

The official release resolves video_tasks to official9007.video_tasks, a writable UUID history view. The existing public.accounts trigger instead needs the legacy queue public.video_tasks, which holds settlement and recovery fields. A save that also changes credentials, proxy or deletion state failed before group assignment with undefined_column.

The database patch sets a function-local search path only for public.guard_video_account_change(). The trigger and its pending-work protection stay enabled. Official sessions still see the UUID view. No application rebuild, global search_path change, business-row update or migration ledger edit.

Both complete, unchanged source trees are in this same commit under ../official-9006-v2.30.2/source and ../official-9007-v2.30.2/source, tree 41620ae774b5b2ed3d91148627cef84d5f1f08b5, upstream 70fbbaf08dc927d82e28d7051879ec4f09596e15.

Run apply.sql exactly once as the function owner against the checked shared schema (psql -X -v ON_ERROR_STOP=1 -f apply.sql). It validates the existing trigger, obtains the migration advisory lock, changes only the function setting, then runs a temporary synthetic trigger check before committing. The guard intentionally refuses other starting states. rollback.sql requires the exact patched state and restores the previous function setting; doing so reintroduces the official name collision.

Verified with an offline schema-only fixture using the official image in writer and reader modes: the original update returned 500, the patched update and group readback succeeded, reverting reproduced 500, and reapplying succeeded. Pending, unsettled and failed-but-retained video work continued to block sensitive edits. Production verification observed a successful account save with a live group, without changing the user's selection.
