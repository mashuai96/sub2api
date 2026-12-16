# Published 2.29.5-riyue-ms.82

Verified on the 9009 writer on December 16, 2026. All 10753 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Based on the complete MS.81 release. Add an exact third ACX recovery origin on
9009; preserve other destinations. Keep terminal encrypted input errors distinct
from generic 400s, prevent layered replay and suppress only short-lived, proven
identical tool conflicts. No new migrations. Verified with MS.81 reader and
MS.80 writer rollback. Traffic selection is independent of this release.
