# Published 2.29.5-riyue-ms.86

Verified on the 9009 writer on December 17, 2026. All 10760 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Based on the complete MS.85 release. Reuse unchanged ingress analysis and
bound shadow work for large requests while retaining final wire verification.
No migrations. Verified with MS.85 reader and MS.84 writer rollback. Traffic selection is independent of this release.
