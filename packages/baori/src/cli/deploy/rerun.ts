import { shellWord } from './shell-word.js'
import type { DeployFlags } from './deploy-flags.js'

/** The command to run again after the first policy could not be sent: references and paths only, no secret, each
 * value one shell word. */
export function rerunOf(flags: DeployFlags): string {
  const parts = [
    'baori deploy',
    `--target ${shellWord(String(flags.target))}`,
    `--environment ${shellWord(flags.environment)}`,
  ]
  for (const [name, value] of [
    ['to', flags.to],
    ['company', flags.company],
    ['credentials', flags.credentials],
    ['account', flags.account],
    ['region', flags.region],
    ['state', flags.state],
    ['sign-key', flags.signKey],
  ] as const)
    if (value !== undefined) parts.push(`--${name} ${shellWord(value)}`)
  return parts.join(' ')
}
