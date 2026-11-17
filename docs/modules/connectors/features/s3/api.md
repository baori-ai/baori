# S3: the API

Driver `s3` from `@baori/connector-s3`, on the Amazon S3 REST API 2006-03-01 or an S3-compatible endpoint, at `https://{site}`. Settings: `site`, the one public host; `account`, the bucket; `region`; `addressing`, `virtual` (the site starts with the bucket) or `path` (the bucket is the first path segment); `key` and `secret` through `env('AWS_ACCESS_KEY_ID')` and `env('AWS_SECRET_ACCESS_KEY')`. Every call is signed with AWS Signature Version 4.

```ts
reports: { driver: 's3', site: 'objects.example-storage.com', account: 'example-reports', region: 'auto', addressing: 'path', key: env('AWS_ACCESS_KEY_ID'), secret: env('AWS_SECRET_ACCESS_KEY') }
```

| Tool           | Access | Scope   | Call                        | Input                                                  |
| -------------- | ------ | ------- | --------------------------- | ------------------------------------------------------ |
| `get-object`   | read   | `read`  | `GET /{Bucket}/{Key}`       | `Key`                                                  |
| `head-object`  | read   | `read`  | `HEAD /{Bucket}/{Key}`      | `Key`                                                  |
| `list-objects` | read   | `read`  | `GET /{Bucket}?list-type=2` | `prefix`, `max-keys` (1 to 1000), `continuation-token` |
| `put-object`   | write  | `write` | `PUT /{Bucket}/{Key}`       | `Key`, `body` (text, at most 1,048,576 characters)     |

`Bucket` is fixed to the connection's bucket. A tool takes only the fields in its row and refuses any other before a request. `get-object` answers `content` and `mediaType`, `head-object` the `content-length`, `content-type`, `etag`, `last-modified` and `x-amz-version-id` headers, `list-objects` S3's XML under `content`, and `put-object` the `etag`, `x-amz-version-id` and `x-amz-checksum-sha256` headers. The put is sent once and never again.

No webhook entry is offered for S3.
