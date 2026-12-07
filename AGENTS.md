# Sub MS Release Source Publication

The user requires the complete source of every deployed release to be committed
and pushed to GitHub after deployment and health/compatibility checks pass.
Deployment alone does not complete a release.

- Publish the exact verified release source, including all retained custom
  changes, migrations, dependency lockfiles, local dependency patches, embedded
  build resources and necessary test fixtures. Record the release source
  manifest separately from the Git commit ID.
- The configured source repository is mashuai96/sub2api, branch main. Read its
  current remote head and preserve independent remote work. Use fast-forward
  pushes only. Do not force-push.
- When the shared checkout contains unrelated unpublished changes, construct
  the release commit from its verified complete source snapshot. Preserve the
  shared working tree, index and local branch, and retain an accessible local
  release ref. Do not indiscriminately stage the entire shared checkout.
- Exclude real credentials, live configurations, customer data, production logs,
  dependency directories, caches and disposable binaries. Published upstream
  test certificates and required source assets are fixtures, not live secrets;
  verify their provenance before including them.
- Verify the pushed remote commit and its complete source manifest. Report the
  Git commit and publication result separately from deployment verification.
- If publication is blocked, preserve the healthy application and source, report
  the actual blocker, and complete publication without redeploying unnecessarily.
- Clean only task-owned disposable publication files after verification. Keep
  release source, evidence and rollback artifacts.
