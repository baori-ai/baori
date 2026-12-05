import type { Reference } from './types.ts'

/** Fetches an address of the runtime, with whatever credentials the caller's runtime needs. */
export type Fetcher = (href: string) => Promise<Response>

/** The reference an event body carries in place of a large value, or undefined when it carries none. */
export function referenceOf(body: unknown): Reference | undefined {
  if (typeof body !== 'object' || body === null || !('ref' in body)) {
    return undefined
  }
  const ref = body.ref
  if (typeof ref !== 'object' || ref === null || typeof (ref as Reference).href !== 'string') {
    return undefined
  }
  return ref as Reference
}

/** Gives an event body whole: a body carrying a reference is fetched from its href, which checks run permission. */
export async function resolve(body: unknown, fetcher: Fetcher): Promise<unknown> {
  const ref = referenceOf(body)
  if (ref === undefined) {
    return body
  }
  const answer = await fetcher(ref.href)
  if (!answer.ok) {
    throw new Error(`the reference ${ref.href} answered ${String(answer.status)}`)
  }
  return answer.json()
}
