import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'

const NOVEMBER = 'reports/2026/november.csv'

void test('AC-40: the fake reads an object, its headers and a listing in the S3 shapes', () => {
  assert.match(fake['get-object']({ Key: NOVEMBER }).content, /november,42/u)
  const head = fake['head-object']({ Key: NOVEMBER })
  assert.equal(head['content-type'], 'text/csv')
  assert.match(head.etag, /^"[0-9a-f]{32}"$/u)
  const listed = fake['list-objects']({ prefix: 'reports/', 'max-keys': 1 })
  assert.equal(listed.mediaType, 'application/xml')
  assert.match(listed.content, /<KeyCount>1<\/KeyCount>.*<IsTruncated>true<\/IsTruncated>/u)
  assert.match(fake['list-objects']().content, /<KeyCount>3<\/KeyCount>/u)
})

void test('AC-40: a put stores the text and a get reads it back, and a missing key is a 404', () => {
  const put = fake['put-object']({ Key: 'notes/a&b<c>.txt', body: 'hello' })
  assert.match(put.etag, /^"[0-9a-f]{32}"$/u)
  assert.equal(fake['get-object']({ Key: 'notes/a&b<c>.txt' }).content, 'hello')
  assert.match(fake['list-objects']({ prefix: 'notes/a' }).content, /a&amp;b&lt;c&gt;/u)
  assert.equal(fake['put-object']({ Key: 'notes/empty.txt' }).etag.length, 34)
  assert.throws(() => fake['get-object']({ Key: 'missing.txt' }), /404 NoSuchKey/u)
})

void test('AC-29: the fake refuses a key that leaves the bucket, another bucket and a body too large', () => {
  for (const Key of [
    '../x',
    '/x',
    '%2e%2e/x',
    'a\\b',
    'a//b',
    's3://other/x',
    'arn:aws:s3:::o/x',
    '',
  ])
    assert.throws(() => fake['get-object']({ Key }), /400 InvalidArgument/u, Key)
  assert.throws(() => fake['get-object']({ Key: 'x'.repeat(1025) }), /400/u)
  assert.throws(() => fake['head-object']({ Bucket: 'other-bucket' }), /403 AccessDenied/u)
  assert.throws(
    () => fake['put-object']({ Key: 'big.txt', body: 'x'.repeat(1048577) }),
    /larger than the tool takes/u,
  )
})
