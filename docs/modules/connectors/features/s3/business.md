# S3

A business that keeps reports, exports or notes as objects in one Amazon S3 bucket, or in an S3-compatible store, can let an agent read an object, check its size and last change, list the objects under a prefix, and write a text object. Each write waits for a person to approve the exact key and content shown to them.

- **Signing in.** The connection holds an access key id and a secret access key, read from `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`, and names one host, one bucket, its region and its addressing. Every call goes to that one host, inside that one bucket, and no other.
- **Permissions.** S3 uses IAM policies, not scopes. Baori names its own `read` and `write`, and the README gives the smallest IAM policy: `s3:GetObject`, `s3:ListBucket` and `s3:PutObject` on the one bucket.
- **Keys.** A key that climbs out of its folder, starts at the root, holds a backslash or an encoded dot, or names another bucket is refused before any call.
- **Writes.** `put-object` replaces any object at the key and is sent once, never retried, so it never overwrites a newer object another writer stored in between.
- **Left out.** Deleting objects and every bucket-level change, such as its policy or its notifications: a delete cannot be undone without versioning, and a bucket change reaches every object.
- **Events.** None. S3 sends its event notifications to SNS, SQS, Lambda or EventBridge, never to a signed web address.
- **Untrusted text.** Object content and keys are data: they never add a tool or start a write.
- **Personal data.** Object content may hold personal data, so it is classed personal and the usual redaction and retention apply.
- **Play.** The fake answers every tool, the put included, so an agent plays with no key.
