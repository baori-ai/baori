# S3: research and path

Research step R-s3, done before any code. Every fact below was read on AWS's own pages on 17 November 2026. A fact not found there is written as not found.

## Path

The HTTP executor on the S3 REST API, with AWS Signature Version 4 written in the guard from the Go standard library (crypto/hmac, crypto/sha256): no AWS SDK and no new dependency. AWS's MCP servers offer one generic tool, `call_aws`, which runs any AWS CLI command the role allows, far wider than one bucket's reads and write, so none is wrapped.

## Vendor facts

| Fact                                                                                                                                                         | Source                                                                                                                                                                                             |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The AWS API MCP Server's one tool, `call_aws`, "Executes AWS CLI commands"; IAM decides what it may do                                                       | [AWS API MCP Server](https://awslabs.github.io/mcp/servers/aws-api-mcp-server)                                                                                                                     |
| SigV4: canonical request, string to sign, derived key; host and every `x-amz-` header signed; content-type signed when sent; S3 needs `x-amz-content-sha256` | [create a signed request](https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_sigv-create-signed-request.html)                                                                              |
| S3 supports virtual-hosted and path-style access in all Regions                                                                                              | [virtual hosting](https://docs.aws.amazon.com/AmazonS3/latest/userguide/VirtualHosting.html)                                                                                                       |
| GetObject takes `response-content-type`                                                                                                                      | [GetObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html)                                                                                                                    |
| HeadObject answers the object's metadata without its body                                                                                                    | [HeadObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html)                                                                                                                  |
| ListObjectsV2 "Returns some or all (up to 1,000) of the objects"; `max-keys` defaults to 1,000                                                               | [ListObjectsV2](https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html)                                                                                                            |
| PutObject takes `x-amz-checksum-sha256`; it stores the whole object, the last write wins                                                                     | [PutObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html), [checking object integrity](https://docs.aws.amazon.com/AmazonS3/latest/userguide/checking-object-integrity.html) |
| A key is at most 1,024 bytes; keys holding `../` are valid                                                                                                   | [object keys](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-keys.html)                                                                                                              |
| Event notifications go to SNS, SQS, Lambda or EventBridge                                                                                                    | [event notifications](https://docs.aws.amazon.com/AmazonS3/latest/userguide/NotificationHowTo.html)                                                                                                |

## Choices

- **Signing.** The `sigv4` sign-in signs each attempt at the guard's clock; the secret, the Authorization header and each signature are taken out of every answer, sentence and log. No presigned address is made. AWS's published test vectors (get-vanilla, its query cases, post with a form body, and the S3 examples) prove the signature in `runtime/internal/sigv4`.
- **Bucket.** Fixed per connection through `accountField: Bucket`; the guard also checks the path names that bucket and a virtual host starts with it.
- **Keys.** Refused before any call when they climb, start at the root, or hold a backslash, a percent sign or a control character, in the schema and again in the guard.
- **Put.** Sent once, never retried, though idempotent by nature, so it never overwrites a newer object.
- **Fixture.** The vendor fixture recomputes each signature from the secret and answers 403 to one that does not match.

## Unconfirmed

- Whether every S3-compatible endpoint honours `response-content-type` and `x-amz-checksum-sha256`.
- AWS's SigV4 test suite page now redirects; the same vectors are kept by AWS in awslabs/aws-c-auth.
