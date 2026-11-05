/** The folder Node's test runner collects coverage in, when a test run asks for it. */
export const coverageFolder: string | undefined = process.env.NODE_V8_COVERAGE

/** The environment of a go build: this one, with go's temporary work inside the given folder. */
export const goTempEnvironment = (folder: string): NodeJS.ProcessEnv => ({
  ...process.env,
  GOTMPDIR: folder,
})

/** Drops every environment variable but the named one, what the platform adds at start included. */
export function keepOnlyInEnvironment(kept: string): void {
  for (const name of Object.keys(process.env)) {
    if (name !== kept) Reflect.deleteProperty(process.env, name)
  }
}
