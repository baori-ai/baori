import { devBearer } from '../dev/dev-key.js'

/** The headers of a call to the guard: JSON, and the key given or the dev key in fakes mode. */
export const guardHeaders = (key: string | undefined): Record<string, string> => ({
  'content-type': 'application/json',
  ...(key === undefined ? devBearer : { authorization: `Bearer ${key}` }),
})

/** The sentence a guard answer carries in its error field, if it carries one. */
export const sentenceIn = (body: unknown): string | undefined =>
  typeof body === 'object' && body !== null && 'error' in body && typeof body.error === 'string'
    ? body.error
    : undefined
