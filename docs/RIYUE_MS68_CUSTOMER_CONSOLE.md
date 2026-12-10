# Riyue MS.68 customer console

Based on the complete published MS.67 source and upstream v2.28.4.

- Customer pages fill the available desktop width, with readable controls,
  consistent light/dark surfaces and responsive mobile cards.
- API keys have a page heading and grouped filters. Tables fit their records
  rather than stretching a mostly empty body to the viewport height.
- Use and edit stay directly accessible. Configuration, imports, status and
  deletion remain available in an accessible, keyboard-operated More menu.
- Teleported customer dialogs inherit the customer appearance. Administrator
  and observer navigation, permissions and existing controls remain intact.
- All existing custom billing, cache audit, image access and upstream-response
  policies are retained. Upstream pool error protection remains opt-in.
- No new migration relative to MS.67. The intended target is the 9010 reader;
  the 9009 writer, traffic routes and business pricing are preserved.

Verification includes isolated synthetic user/browser interactions, upstream
regressions, real local database and Redis compatibility, and rollback to the
previous 9010 image. No paid inference or customer credential replay is needed.
