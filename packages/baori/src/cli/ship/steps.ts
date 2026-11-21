import { shipStepFailed } from '../../errors/deploy/deploy-errors.js'

/** Hides every secret value in a sentence before it is printed. */
export function scrub(text: string, secrets: readonly (string | undefined)[]): string {
  return secrets.reduce<string>(
    (said, secret) =>
      secret === undefined || secret === '' ? said : said.split(secret).join('[hidden]'),
    text,
  )
}

/** A named step of baori ship: how to recover when it fails, and the secrets to hide. */
export interface Step {
  readonly name: string
  readonly recover: string
  readonly secrets: readonly (string | undefined)[]
}

/** Runs one named step; a failure names the step and how to recover, with every secret hidden. */
export async function step<T>(
  { name, recover, secrets }: Step,
  work: () => Promise<T>,
): Promise<T> {
  try {
    return await work()
  } catch (error) {
    const said = scrub(error instanceof Error ? error.message : String(error), secrets)
    throw shipStepFailed(name, said.replace(/\.$/u, ''), recover)
  }
}

/** Every field of the release, one line each, in the order it is sent. */
export function fieldsOf(value: unknown, prefix = ''): string[] {
  if (Array.isArray(value))
    return value.flatMap((item, at) => fieldsOf(item, `${prefix}[${String(at)}]`))
  if (value !== null && typeof value === 'object') {
    return Object.entries(value).flatMap(([key, inner]) =>
      fieldsOf(inner, prefix === '' ? key : `${prefix}.${key}`),
    )
  }
  return [`${prefix}: ${String(value)}`]
}
