/** baori --version, baori --help and baori <command> --help: answers that need no project, network or setting. */
import { readFileSync } from 'node:fs'

import { helpTable } from './table.js'

/** Read when it is asked for: a release sets the number after the build. */
const ownManifest = new URL('../../../package.json', import.meta.url)

const installedVersion = (): string =>
  (JSON.parse(readFileSync(ownManifest, 'utf8')) as { version: string }).version

/** One line for each command that a person or a CI job types. */
function commandList(): string[] {
  const shown = [...helpTable].filter(([, entry]) => entry.hidden === undefined)
  const width = Math.max(...shown.map(([name]) => name.length))
  return [
    'The commands of Baori. Add --help to one to see how it is used.',
    '',
    ...shown.map(([name, { words }]) => `  baori ${name.padEnd(width)}  ${words}`),
  ]
}

/** Whether the words after a command ask for its help: anywhere before a lone --. */
function asksForHelp(rest: readonly string[]): boolean {
  const end = rest.indexOf('--')
  const before = end === -1 ? rest : rest.slice(0, end)
  return before.includes('--help') || before.includes('-h')
}

/**
 * The lines that answer a call for the version or for help, or nothing when it is neither. It is read before a command
 * sees its words, so a command that erases, sends or deploys never starts.
 */
export function helpFor([first = '', ...rest]: readonly string[]): readonly string[] | undefined {
  if (first === '--version' || first === '-v') return [installedVersion()]
  if (first === '--help' || first === '-h' || first === 'help') return commandList()
  return asksForHelp(rest) ? helpTable.get(first)?.usage : undefined
}
