# Riyue MS.90 cache billing integration

This release integrates official Sub2API 2.30.2 production revision
`f12d9c9bf7ec7571514370632a4019125bad32a3` into the complete Riyue release source.
The published MS.89 source (`a7a03268c0d17ac853219aa045bc945506ecd782`) and
MS.87 source (`85445ff5de673a54ac72e7ee9de6b5b84882e01f`) were reconciled before
packaging. Source publication starts from repository main
`5232b034830ff085e6eb6480008223a116e59835`.

## Customer usage and procurement cost

- Cache read settings, user exemptions, small-input account switching, and usage
  timing/TPS/cache details are retained. Existing settings are not reset.
- The customer response usage, customer usage history, and customer billing use
  the same adjusted cache amount. Removed cache tokens become ordinary input;
  total input and generated output are preserved. OpenAI reports total input
  including cached input; Anthropic reports ordinary input separately.
- Sampling is frozen once for the request, including compaction iterations.
  Integer allocation preserves each step's total input and pricing tier.
- Account procurement costs continue to use the original upstream tokens,
  original step usage, account pricing and account multiplier. Customer
  adjustments do not change the procurement basis.
- Customer DTOs omit original cache audit and procurement costs. Administrators
  retain the audit information. Disabled settings and exempt users preserve the
  original behavior.

## Integration details

The newer auth projection retains subsite, team and allowed-account information.
Video read binding follows the official read-only path. Default TTFT follows
the official created/in_progress semantics; visible-output TTFT and actual body
timing remain separately available. The new video history foreign key targets
the official `video_task_history` table. Model plaza pricing follows production
PR #1391 without changing saved group or account prices.

## Validation and release scope

Tests cover customer/account billing separation, compaction and multiple steps,
protocol usage transforms, disabled/exempt behavior, concurrency, auth
projection, timing, frontend switches and older-writer metadata preservation.
The full production database backup is restored into an isolated network to
test migrations, idempotence, and both previous releases against the new schema.
Only the 9010 application is replaced. The 9009 application, shared business
configuration, ACX, WAF and proxy routes are preserved. No paid inference or
customer request replay is used for verification.

Exact test outcomes, source manifests, deployment, rollback and cleanup evidence
are retained by the operator under `ops/reports/subms2-cache-9010`.
