/**
 * Reads the Fulcio claims out of a certificate's DER bytes: the extensions under 1.3.6.1.4.1.57264.1., the legacy
 * ones (.1 to .6) as raw text and the later ones as a DER UTF8String, the way the verifiers read them. Only called on
 * a certificate the keyless check verified, or one it is about to verify before anything is kept.
 */

interface Node {
  readonly tag: number
  readonly body: Buffer
  readonly end: number
}

const fulcioPrefix = '1.3.6.1.4.1.57264.1.'
const legacy = new Set(['1', '2', '3', '4', '5', '6'].map((n) => `${fulcioPrefix}${n}`))

const nodeAt = (bytes: Buffer, at: number): Node => {
  const tag = bytes[at]
  const first = bytes[at + 1]
  if (tag === undefined || first === undefined) throw new Error('short DER')
  const width = first < 0x80 ? 0 : first & 0x7f
  let length = first
  if (width > 0) length = bytes.subarray(at + 2, at + 2 + width).reduce((n, b) => n * 256 + b, 0)
  const start = at + 2 + width
  if (start + length > bytes.length) throw new Error('short DER')
  return { tag, body: bytes.subarray(start, start + length), end: start + length }
}

const children = (body: Buffer): Node[] => {
  const nodes: Node[] = []
  for (let at = 0; at < body.length; at = nodes.at(-1)?.end ?? body.length)
    nodes.push(nodeAt(body, at))
  return nodes
}

const oidOf = (body: Buffer): string => {
  const head = body[0] ?? 0
  const parts = [Math.floor(head / 40), head % 40]
  let value = 0
  for (const byte of body.subarray(1)) {
    value = value * 128 + (byte & 0x7f)
    if (byte < 0x80) {
      parts.push(value)
      value = 0
    }
  }
  return parts.join('.')
}

const utf8Of = (value: Buffer): string | undefined => {
  try {
    const node = nodeAt(value, 0)
    return node.tag === 0x0c && node.end === value.length ? node.body.toString('utf8') : undefined
  } catch {
    return undefined
  }
}

const extensionsOf = (der: Buffer): Node[] => {
  const tbs = children(nodeAt(der, 0).body)[0]
  const wrapper = children(tbs?.body ?? Buffer.alloc(0)).find((node) => node.tag === 0xa3)
  const list = wrapper === undefined ? undefined : children(wrapper.body)[0]
  return list === undefined ? [] : children(list.body)
}

/** The Fulcio claims of a certificate by OID; a certificate that is not DER gives none. */
export function fulcioClaims(der: Uint8Array): Map<string, string> {
  const claims = new Map<string, string>()
  let extensions: Node[]
  try {
    extensions = extensionsOf(Buffer.from(der))
  } catch {
    return claims
  }
  for (const extension of extensions) {
    const parts = children(extension.body)
    const oid = oidOf(parts[0]?.body ?? Buffer.alloc(0))
    const value = parts.at(-1)?.body ?? Buffer.alloc(0)
    if (!oid.startsWith(fulcioPrefix)) continue
    const text = legacy.has(oid) ? value.toString('utf8') : utf8Of(value)
    if (text !== undefined) claims.set(oid, text)
  }
  return claims
}
