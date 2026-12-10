# Compact table sorting indicators

Built from the complete published 2.28.4-riyue-ms.68 source. Publish only 9009.
The shared DataTable now uses small rounded chevrons with explicit component
dimensions, preventing the customer shell SVG rule from enlarging each arrow
to 19px. Both directions remain visible and the active direction is highlighted.
Sort handlers, persistence, server ordering, slots, mobile controls and aria-sort
are unchanged. No database migration, pricing or route change is included.
