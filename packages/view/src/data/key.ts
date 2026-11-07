/** The built-in dev key. A guard accepts it in fakes mode only; @baori/contract holds the same string. */
export const DEV_KEY = 'DEV_KEY'

/** The headers every call to the guard carries: the key as a bearer. */
export const bearer = (key: string): Readonly<Record<string, string>> => ({
  authorization: `Bearer ${key}`,
})
