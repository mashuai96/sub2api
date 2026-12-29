# Riyue Sub MS cache-billing scope

User-approved scope, 2026-12-29: use official v2.33.1 product behavior and retain
only account cache-read billing controls, user exemptions, matching downstream
usage and customer billing, original upstream account costs, and their usage
table displays. Earlier blanket retention of all custom features is superseded.

MS.98 removes the small-input account-switching implementation and UI. The
Turnstile login exemption default, Beijing-midnight API Key daily window,
priority-scheduling applicability, notifications, and product feature policies
follow the pinned official source. Existing operator settings are not rewritten.

Cache adjustments move tokens between cached and uncached input categories.
They do not change actual provider cache hits, output tokens, or input totals.
OpenAI total input includes cached tokens; protocol-specific fields retain
their definitions. Customer charges use the projected usage. Account costs and
quotas use the original provider usage with the existing account pricing rules.

Historical migration checksums and deployed table-name compatibility are kept
separately from product behavior. Destructive cleanup migrations do not run as
part of this single-slot upgrade, and historical accounts/data are not erased.
Compatibility and mixed-version acceptance must be documented before deployment.

Release source publication, isolated tests and reviewed cleanup remain required.
Only the authorized deployment slot may be replaced; routing is managed by the
operator. A version published to a standby slot does not change the active slot.
