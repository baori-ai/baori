const BUCKET = 'example-reports'
const changed = 'Tue, 17 Nov 2026 09:00:00 GMT'

const fold = (text) => {
  let sum = 2166136261
  for (const char of text) sum = Math.imul(sum ^ char.charCodeAt(0), 16777619) >>> 0
  return sum.toString(16).padStart(8, '0')
}

const tagOf = (body) => `"${[1, 2, 3, 4].map((seed) => fold(`${seed}${body}`)).join('')}"`

const objects = new Map([
  ['reports/2026/november.csv', 'month,orders\nnovember,42\n'],
  ['reports/2026/october.csv', 'month,orders\noctober,37\n'],
  ['notes/readme.txt', 'Quarterly reports live under reports/.\n'],
])

const UNSAFE = /[\\%]|\/\/|(?:^|\/)\.\.?(?:\/|$)|^(?:s3|arn):/iu

const controlled = (key) =>
  [...key].some((char) => char.charCodeAt(0) < 32 || char.charCodeAt(0) === 127)

const refused = (message) => new Error(`400 InvalidArgument: ${message}`)

const bucketOf = (input) => {
  const bucket = input.Bucket ?? BUCKET
  if (bucket !== BUCKET)
    throw new Error('403 AccessDenied: the connection reaches only its own bucket.')
  return bucket
}

const keyOf = (input) => {
  bucketOf(input)
  const key = String(input.Key ?? 'reports/2026/november.csv')
  if (
    key === '' ||
    key.startsWith('/') ||
    key.length > 1024 ||
    UNSAFE.test(key) ||
    controlled(key)
  ) {
    throw refused('the object key could leave the bucket, so nothing was sent.')
  }
  return key
}

const held = (input) => {
  const key = keyOf(input)
  if (!objects.has(key)) throw new Error('404 NoSuchKey: The specified key does not exist.')
  return [key, objects.get(key)]
}

const escaped = (text) =>
  text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')

function listObjects(input = {}) {
  const prefix = String(input.prefix ?? '')
  const most = Math.min(Number(input['max-keys'] ?? 1000), 1000)
  const keys = [...objects.keys()].filter((key) => key.startsWith(prefix)).sort()
  const page = keys.slice(0, most)
  const contents = page.map(
    (key) =>
      `<Contents><Key>${escaped(key)}</Key><LastModified>2026-11-17T09:00:00.000Z</LastModified>` +
      `<ETag>${tagOf(objects.get(key))}</ETag><Size>${objects.get(key).length}</Size>` +
      '<StorageClass>STANDARD</StorageClass></Contents>',
  )
  const content =
    '<?xml version="1.0" encoding="UTF-8"?>' +
    '<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">' +
    `<Name>${bucketOf(input)}</Name><Prefix>${escaped(prefix)}</Prefix><KeyCount>${page.length}</KeyCount>` +
    `<MaxKeys>${most}</MaxKeys><IsTruncated>${keys.length > page.length}</IsTruncated>` +
    `${contents.join('')}</ListBucketResult>`
  return { content, mediaType: 'application/xml' }
}

function putObject(input = {}) {
  const key = keyOf(input)
  const body = String(input.body ?? '')
  if (body.length > 1048576) throw refused('the object is larger than the tool takes.')
  objects.set(key, body)
  return { etag: tagOf(body) }
}

export default {
  'get-object': (input = {}) => ({
    content: held(input)[1],
    mediaType: 'application/octet-stream',
  }),
  'head-object': (input = {}) => {
    const [, body] = held(input)
    return {
      'content-length': String(body.length),
      'content-type': 'text/csv',
      etag: tagOf(body),
      'last-modified': changed,
    }
  },
  'list-objects': listObjects,
  'put-object': putObject,
}
