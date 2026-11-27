/** Hides every secret value in a sentence before it is printed. */
export function scrub(text: string, secrets: readonly (string | undefined)[]): string {
  return secrets.reduce<string>(
    (said, secret) =>
      secret === undefined || secret === '' ? said : said.split(secret).join('[hidden]'),
    text,
  )
}
