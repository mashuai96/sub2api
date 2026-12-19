# Published 2.29.5-riyue-ms.89

Verified on the 9009 writer on December 19, 2026. All 10773 release files match
the deployment manifest. The manifest fingerprint is separate from the Git commit.

Based on the complete MS.88 release. Distinguish gateway capacity, authorization
changes and historical conflicts without granting additional replay rights.
Add bounded model recovery, explicit raw Chat compatibility and native image
diagnoses. Audit skips are counted, while repeated warnings are rate limited.
Separate provider rejections from receipt review, and expose a read-only
gateway dashboard under the existing operations read permission.
The optional SUBMS_CHAT_COMPLETION_TOKEN_ROUTES setting contains an explicit
comma-separated list of account_id:model pairs; it defaults to empty.
Preserve explicit thread-only delivery scope and compare only unambiguous,
identical decoded tool receipts. Unknown or conflicting results do not replay.
No new migrations. Verified with MS.87 reader and MS.88 writer rollback.
The independent upstream 9007 archive is retained from the publication parent.
