/** The notices the build tells a person about: lines that stop nothing, collected while one agent is built. */
const noted: string[] = []

/** Notes one line for the build to print. */
export function notice(line: string): void {
  noted.push(line)
}

/** The lines noted since the last call, each once, which it clears. */
export function takeNotices(): string[] {
  return [...new Set(noted.splice(0))]
}
