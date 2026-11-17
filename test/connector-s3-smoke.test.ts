import assert from 'node:assert/strict'
import { createHash, createHmac } from 'node:crypto'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const wanted = ['S3_SMOKE_BUCKET', 'S3_SMOKE_REGION', 'S3_SMOKE_KEY_ID', 'S3_SMOKE_SECRET']
const BUCKET = /^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/u
const REGION = /^[a-z0-9-]{1,32}$/u

export function s3SmokeOff(env: Env): string | undefined {
  const absent = wanted.filter((name) => (env[name] ?? '') === '')
  if (absent.length === wanted.length) return `the S3 smoke is off: set ${wanted.join(', ')}`
  if (absent.length > 0) return `the S3 smoke did not run: set ${absent.join(', ')}`
  return BUCKET.test(env.S3_SMOKE_BUCKET ?? '') && REGION.test(env.S3_SMOKE_REGION ?? '')
    ? undefined
    : 'the S3 smoke did not run: S3_SMOKE_BUCKET must be a bucket name and S3_SMOKE_REGION a region, such as eu-west-1'
}

const sha = (text: string): string => createHash('sha256').update(text).digest('hex')
const mac = (key: string | Buffer, text: string): Buffer =>
  createHmac('sha256', key).update(text).digest()

function signedList(env: Env, at: Date): { address: string; headers: Record<string, string> } {
  const region = env.S3_SMOKE_REGION ?? ''
  const host = `${env.S3_SMOKE_BUCKET ?? ''}.s3.${region}.amazonaws.com`
  const stamp = at.toISOString().replaceAll(/[-:]|\.\d{3}/gu, '')
  const day = stamp.slice(0, 8)
  const query = 'list-type=2&max-keys=1'
  const empty = sha('')
  const canonical = `GET\n/\n${query}\nhost:${host}\nx-amz-content-sha256:${empty}\nx-amz-date:${stamp}\n\nhost;x-amz-content-sha256;x-amz-date\n${empty}`
  const scope = `${day}/${region}/s3/aws4_request`
  const toSign = `AWS4-HMAC-SHA256\n${stamp}\n${scope}\n${sha(canonical)}`
  let key = mac(`AWS4${env.S3_SMOKE_SECRET ?? ''}`, day)
  for (const part of [region, 's3', 'aws4_request']) key = mac(key, part)
  const signature = createHmac('sha256', key).update(toSign).digest('hex')
  return {
    address: `https://${host}/?${query}`,
    headers: {
      'x-amz-content-sha256': empty,
      'x-amz-date': stamp,
      authorization: `AWS4-HMAC-SHA256 Credential=${env.S3_SMOKE_KEY_ID ?? ''}/${scope}, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=${signature}`,
    },
  }
}

void test('AC-44: the S3 smoke skips with no S3_SMOKE_ env, and says what to set', (t) => {
  const all = {
    S3_SMOKE_BUCKET: 'example-reports',
    S3_SMOKE_REGION: 'eu-west-1',
    S3_SMOKE_KEY_ID: 'k',
    S3_SMOKE_SECRET: 's',
  }
  assert.match(s3SmokeOff({}) ?? '', /is off: set S3_SMOKE_BUCKET/u)
  assert.match(
    s3SmokeOff({ ...all, S3_SMOKE_SECRET: '' }) ?? '',
    /did not run: set S3_SMOKE_SECRET$/u,
  )
  assert.match(s3SmokeOff({ ...all, S3_SMOKE_BUCKET: 'a/../b' }) ?? '', /bucket name/u)
  assert.equal(s3SmokeOff(all), undefined)
  const signed = signedList(all, new Date('2026-11-17T09:00:00Z'))
  assert.equal(
    signed.address,
    'https://example-reports.s3.eu-west-1.amazonaws.com/?list-type=2&max-keys=1',
  )
  assert.match(
    signed.headers.authorization ?? '',
    /Credential=k\/20261117\/eu-west-1\/s3\/aws4_request/u,
  )
  const reason = s3SmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (s3SmokeOff(process.env) === undefined)
  void test('AC-44: with a key, one ListObjectsV2 page of one key reads, changing nothing', async () => {
    const { address, headers } = signedList(process.env, new Date())
    const answer = await fetch(address, { headers, redirect: 'error' })
    const text = await answer.text()
    assert.equal(answer.status, 200, `S3 answered ${String(answer.status)}`)
    for (const value of [process.env.S3_SMOKE_SECRET ?? '', headers.authorization ?? ''])
      assert.equal(text.includes(value), false, 'the answer echoed a secret')
    assert.match(text, /<ListBucketResult/u)
  })
