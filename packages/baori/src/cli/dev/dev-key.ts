import { devKey } from '@baori/contract'

export { devKey }

/** The header baori dev sends the guard with every call: the dev key, which a fakes guard accepts. */
export const devBearer: Readonly<Record<string, string>> = { authorization: `Bearer ${devKey}` }
