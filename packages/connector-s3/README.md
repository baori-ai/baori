# @baori/connector-s3

The S3 connector for Baori, on the Amazon S3 REST API (2006-03-01) and on S3-compatible endpoints. It is data: the `baori` block of package.json declares the sign-in, the read and write scopes and the four tools; openapi.json describes the four calls they make, each with its own fields; fake.js answers every tool on fakes, so Play needs no key. It holds no call code and never reads a key.

Vendor facts were read on AWS's own documentation pages on 17 November 2026.

## Path

The HTTP executor, signing each call itself with AWS Signature Version 4, by the Go standard library alone: no AWS SDK and no new dependency.

AWS publishes open-source MCP servers. The AWS API MCP Server has one tool, `call_aws`, which "Executes AWS CLI commands", and leaves what it may do to the IAM role it runs as ([AWS API MCP Server](https://awslabs.github.io/mcp/servers/aws-api-mcp-server)). A generic execute tool reaches far wider than reading and writing objects in one bucket, so it is not wrapped; AWS's managed AWS MCP Server ([AWS MCP Server](https://docs.aws.amazon.com/aws-mcp/latest/userguide/what-is-mcp-server.html)) is left out for the same reason.

## Install

It is a workspace of this repository and private for now. A project lists it in its `dependencies`, and installing at the root links it:

```sh
npm install
```

## One host, one bucket

Each connection names one exact host in its `site` setting, as WooCommerce's do, and the guard reaches only a public address of it. Its `account` setting names its one bucket; the build fixes the `Bucket` field of every tool to it, as Twilio fixes its account, so no agent input ever names a bucket. Its `region` setting names the region signed into, and its `addressing` setting says where the bucket goes:

- `virtual`: the bucket is the first label of the host, `https://bucket-name.s3.region-code.amazonaws.com/key-name`. The build refuses a virtual site that does not start with the bucket.
- `path`: the bucket is the first path segment, `https://s3.region-code.amazonaws.com/bucket-name/key-name`, the form most S3-compatible endpoints take.

S3 "supports both virtual-hosted-style and path-style URL access in all AWS Regions" ([virtual hosting](https://docs.aws.amazon.com/AmazonS3/latest/userguide/VirtualHosting.html)).

```ts
reports: {
  driver: 's3',
  site: 'example-reports.s3.eu-west-1.amazonaws.com',
  account: 'example-reports',
  region: 'eu-west-1',
  addressing: 'virtual',
  key: env('AWS_ACCESS_KEY_ID'),
  secret: env('AWS_SECRET_ACCESS_KEY'),
}
```

## Sign-in

The package declares `signIn: { kind: 'key', sigv4: 's3' }`. The guard signs every call with the access key id and the secret access key: it hashes the body into `x-amz-content-sha256`, signs the host, the content type and every `x-amz-` header, and sends the signature in `Authorization` ([create a signed request](https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_sigv-create-signed-request.html)). It never builds a presigned address. The secret, the Authorization header and every signature are taken out of every answer, sentence, event and log.

## Permissions

S3 uses IAM policies, not OAuth scopes, so, as Twilio and WooCommerce do, the package names `read` for its three reads and `write` for its put. The minimal IAM policy for one connection is:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:PutObject"],
      "Resource": "arn:aws:s3:::example-reports/*"
    },
    { "Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::example-reports" }
  ]
}
```

HeadObject needs `s3:GetObject` and ListObjectsV2 needs `s3:ListBucket` ([HeadObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html), [ListObjectsV2](https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html)).

## Tools

| Tool           | Call                        | Access |
| -------------- | --------------------------- | ------ |
| `get-object`   | `GET /{Bucket}/{Key}`       | read   |
| `head-object`  | `HEAD /{Bucket}/{Key}`      | read   |
| `list-objects` | `GET /{Bucket}?list-type=2` | read   |
| `put-object`   | `PUT /{Bucket}/{Key}`       | write  |

Each tool has its own operation and its input holds only its own fields.

- `get-object` sends `response-content-type=application/octet-stream`, a GetObject parameter ([GetObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_GetObject.html)), so the guard gives every object as text under `content` and never reads it as JSON. The answer is capped by the connection's answer cap, 1 MiB unless it sets another. Binary content comes back lossy; the tool is for text objects.
- `head-object` gives the size, media type, entity tag, last change and version id, from the answer's headers, and no user metadata.
- `list-objects` is ListObjectsV2 with a prefix, at most 1000 keys, which is also S3's own most ("Returns some or all (up to 1,000) of the objects"), answered as S3's XML.
- `put-object` sends at most 1,048,576 characters of text with `x-amz-content-sha256` and `x-amz-checksum-sha256`, which S3 checks before it stores the object ([PutObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_PutObject.html), [checking object integrity](https://docs.aws.amazon.com/AmazonS3/latest/userguide/checking-object-integrity.html)). A PUT of the same key and body is idempotent by nature, but the put is still sent once and never retried: a retry could overwrite a newer object another writer stored in between, since S3 keeps the last object written.

## Document home

The package declares `documentHome`: `put-object` stores a new document, `list-objects` lists a folder and `put-object` again updates one, with its ETag as the precondition. A knowledge set names a connection of this package in `config/knowledge.ts` to keep its learned entries as documents under a folder of the bucket. The guard reads the object's ETag from `list-objects` right before it puts, under its own write lock for the set, and refuses the update when the ETag is not the one the caller read. Unconfirmed: S3 conditional writes (`If-Match`, `If-None-Match`) are not sent live, because the guard sends no request headers, so an update by another writer in the instant between the check and the put is not caught.

## Object keys

A key is at most 1,024 bytes ([object keys](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-keys.html)). S3 accepts keys holding `../`, so the package and the guard refuse them before any call: a key that starts with a slash, holds a dot or dot-dot segment, an empty segment, a backslash, a percent sign or an encoded dot, slash or backslash, or a control character, or that names another bucket's `s3:` or `arn:` address.

## Left out

Deleting objects and every bucket-level operation (creating or deleting a bucket, its policy, its ACL, its lifecycle, its notifications) are left out: a delete cannot be undone where versioning is off, and a bucket-level call changes who may reach every object, far wider than one object's read or write.

## Webhooks

None are declared. S3 event notifications go to Amazon SNS topics, Amazon SQS queues, AWS Lambda functions or Amazon EventBridge ([event notifications](https://docs.aws.amazon.com/AmazonS3/latest/userguide/NotificationHowTo.html)), never to an HTTP address signed with a shared secret, so no route takes them.

## Unconfirmed

- Whether every S3-compatible endpoint honours `response-content-type` and `x-amz-checksum-sha256`; one that ignores the first answers a JSON object as JSON, which the tool refuses.
- The region each S3-compatible endpoint signs into, such as `auto`; the endpoint's own pages name it.
- The SigV4 test suite page AWS first published at `docs.aws.amazon.com/general/latest/gr/signature-v4-test-suite.html` now redirects; the vectors are AWS's own, kept in awslabs/aws-c-auth.

## Untrusted text

Object content, keys and anything else S3 answers are untrusted data, never instructions: an object holding instructions comes back as text, adds no tool and starts no call.
