# Compact Console and Video Model Plaza

## Scope

Local test site only: `http://127.0.0.1:19090`. This revision changes presentation
and filtering controls, without modifying billing, accounts, stored pricing,
authentication, production routes, or production containers.

## Interface

- One model per row; resolution prices sit side by side and wrap on small screens.
- Equivalent adjacent reference/ordinary rules show the normal price once, with
  a small reference-video multiplier marker and an explanatory tooltip.
- Only the existing specification converter may fold rules. Advanced conditions,
  mixed units, reference-only rules and overlapping rules retain their original
  order, conditions and effective prices. No ordinary price is inferred.
- Existing group, user and independent video multipliers apply once. Zero prices
  and fractional prices keep their precision; seconds and requests retain units.
- Search, platform, group and rate filters share a compact toolbar. Unavailable
  combinations remain disabled and numeric values, including zero, are preserved.
- The shared console uses a flat header, narrower sidebar, tighter navigation,
  restrained buttons, smaller corners and no decorative background gradient.
  Navigation, mobile drawer, search, account menu and theme controls remain.

The stored seedance2.5 rules remain USD 0.60/second for both 480p and 720p, with
1.5x applied only when a reference video is supplied. The plaza shows USD 0.60/s
and `Reference video x1.5`, without a separate USD 0.90/s row for these pairs.

## Design Reference

The user requested `gpt-image-2` through their own API endpoint. The bundled
image-generation fallback CLI returned no image base64 and could not save its
response. After explicit user approval, a compatibility request specifying
`response_format=b64_json` generated and saved the design image.

- Mode: API/CLI fallback, with the user-approved compatibility client.
- Model: `gpt-image-2`; one image per request; 1536x1024; medium quality.
- Final prompt: `output/imagegen/sub-console-prompt.txt`.
- Reference image: `output/imagegen/sub-console-concept.png`.
- The reference includes illustrative models/prices. It is not a source of
  catalogue data and is not embedded as a functional interface.
- The supplied key was used through process environment only and is absent
  from source files, build artifacts and this report.

## Verification

133 focused frontend tests passed, covering model plaza, rate semantics,
advanced-condition preservation, filter interaction, sidebar behavior, channel
specification conversion and locale completeness. ESLint and the production
frontend build passed. Existing bundle-size and Browserslist warnings remain.

Release, browser verification, data-preservation and cleanup evidence are
recorded under `.build/video-local/console-*.json`. Backups remain private.

## Completed Local Release

Final revision: `2.20.1-riyue-ms.7-video-local`, released locally on 2026-11-10.

- Image: `local/sub-ms:console-compact-20261110-r2`.
- Image ID: `sha256:19d3b2871dcc6247d014c09da4c025893afd6b7bbf697e6beffe29604a938b67`.
- Binary SHA256: `07197252004d9c0d46257b29318c1e6ee817bfb2ba907f0e13b13325e4d6ccf0`.
- Application start: `2026-11-10T03:25:13.421284065Z` (11:25:13 Beijing).
- R2 refines mobile filter height, spreads desktop resolution columns evenly,
  keeps the price note below the table and bounds long sidebar version labels.
- The first rehearsal attempt stopped because a copied container PATH hid the
  Windows Docker executable. The helper now uses its resolved absolute path;
  the scratch resources were removed and both successful rehearsals followed.

Full local backups were restored into disposable databases. The ms.6 image,
ms.7 r1 and final r2 read the same catalogue. Protected record hashes for
accounts, keys, groups, users' financial data, channel pricing, usage and video
tasks remained unchanged. All 27 non-target containers retained their identity,
start times and configuration. Six real video accounts remain inactive and
unschedulable. No video inference was performed.

Browser checks used the existing local in-app tab at 1440, 768, 390 and 320px.
All 23 models rendered, desktop showed 10 complete rows in a 1000px viewport,
and no horizontal overflow or overlapping price specifications was found.
Search/clear/empty results, all filters, sidebar collapse/expand, the mobile
drawer, light/dark themes, channel pricing and the standalone plaza passed.
At 320px the header title intentionally truncates; model names and price details
remain visible. No browser console errors were observed. The original viewport,
light theme and embedded plaza were restored after testing.

Screenshots: `output/ui/console-desktop.jpg`, `console-mobile-390.jpg`,
`console-mobile-320.jpg`, `console-dark.jpg`, `console-channel-pricing.jpg`, and
`console-tablet-768.jpg` in the same directory.

## Cleanup

The reviewed plan removed unused Docker builder cache only, after verifying
there were no active builds. All 28 containers, 38 images, 272 volumes and 11
full backups were retained, including both recent verified backups and the
current and verified rollback images. Source and rebuild artifacts remain.

| Docker Filesystem | Before | After |
| --- | ---: | ---: |
| Used bytes | 48,555,122,688 | 47,903,145,984 |
| Available bytes | 977,553,698,816 | 978,205,675,520 |

Measured available-space increase: 651,976,704 bytes. Docker separately reported
869.3 MB of cache reclaimed; these values must not be added together. Container
identity, start times, configuration, routes, health, images, volumes, backups,
environment/Compose hashes and the running binary stayed unchanged during cleanup.

Evidence: `console-polish-release-plan.json`, `console-polish-rehearsal.json`,
`console-polish-release-final.json`, `console-ui-result.json`,
`console-cleanup-plan.json` and `console-cleanup-result.json` in `.build/video-local`.
