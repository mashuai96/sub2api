# Video Diagnostics And Specification Visibility

Date: 2026-11-18 (Asia/Shanghai).
Status: local source change; not a production release.
Base: `b51332b7072d16b55d878d9747e10290c3ff89cc` (ms.44 Git record).

## Scope

- Preserve nested `data.error.code` when a provider reports failed generation.
  An HTTP 2xx polling response is not treated as successful video generation.
  The existing service/account-context sanitizer remains the public error gate.
- Include public error details in task operations. Explain polling success
  versus generation failure and warn against automatic paid resubmission.
- Return `omit_fields` for unsupported `generate_audio` and `watermark` controls.
  A false value still supplies the field; no unsupported option is silently
  removed, and audio/watermark behavior without a control is not guaranteed.
- Derive request and billing specifications at read time. These do not measure
  the output file: `file_verified` stays false server-side and result resolution
  is labelled `billing_metadata_not_file_measurement`.
- Display browser-decoded dimensions separately in the admin preview. Warn
  when dimensions conflict with the requested specification. Browser metadata
  never changes billing, and switching tasks clears previous measurements.
- Apply explicit provider size mappings to sizes derived from resolution/aspect
  ratio as well as explicitly supplied sizes. Orientation-only encodings are
  provider-specific configuration, not a global downgrade or proof of output
  quality. The requested model/tier is preserved.

## Boundaries

No database migration, account configuration, pricing change, resubmission
policy, production access, deployment, Git push or version bump is included.
The separately developed channel-manager interface and migration remain outside
this commit. Existing unpublished documents, fixtures and CI work are retained.

The ms.44 release tests do not validate this follow-up. Commit-time validation
uses a separate snapshot of the committed backend plus only the video overlay,
with network access disabled and cached dependencies; no paid upstream is used.

## Validation

- Frontend `vue-tsc --noEmit`: passed.
- `VideoTaskPreviewDialog.spec.ts`: 11 tests passed.
- Go formatting and selected-file whitespace checks: passed.
- Backend focused simulation: 248 test/subtest entries passed across service
  and handler packages; zero failures and zero skips. This includes all five
  new diagnostics/specification tests and existing video safety/hold checks.
  Command (Go 1.27.4, isolated snapshot, network disabled):

  ```sh
  go test -mod=readonly -p 2 -count=1 -timeout=5m -tags=unit \
    -run 'Test(Video|Veo)' -json ./internal/service ./internal/handler
  ```

  Local evidence: `.build/video-diagnostics-commit-20261118/backend-tests.jsonl`.
  This selects named video tests, not the complete backend or database suite.

These checks are not a production acceptance claim. A future release still
needs its frontend production build, browser/layout verification, persistence
and billing/idempotency acceptance, restore/rollback compatibility checks and
fresh target inspection. No deployment is authorized by this source commit.
