import type { ToolResult } from '../build/image/run-tool.js'
import { deployStepFailed } from '../../errors/deploy/deploy-errors.js'
import type { Io } from '../io.js'
import { scrub } from '../ship/steps.js'
import type { DeployFlags } from './deploy-flags.js'
import type { DeploySeams } from './deploy-command.js'
import { readEnvironment } from '../../config.js'

/** The one JSON line the Go deploy command prints. */
interface GoResult {
  readonly ok: boolean
  readonly step: string
  readonly code: string
  readonly message: string
  readonly recover: string
  readonly digest: string
  readonly kept?: readonly string[]
  readonly estimate?: { readonly line: string; readonly basis: readonly string[] }
}

function parsed(result: ToolResult): GoResult | undefined {
  const line = result.stdout.trim().split('\n').at(-1) ?? ''
  try {
    return JSON.parse(line) as GoResult
  } catch {
    return undefined
  }
}

/** Prints what the Go command did: the estimate lines, or the release and what it kept. */
export function report(result: GoResult, flags: DeployFlags, io: Io): void {
  if (result.estimate !== undefined) {
    io.out(result.estimate.line)
    for (const basis of result.estimate.basis) io.out(`estimate basis: ${basis}`)
    return
  }
  const did = flags.rollback ? 'rolled back to' : 'deployed'
  io.out(`${did} ${result.digest} on ${String(flags.target)} for ${flags.environment}`)
  for (const kept of result.kept ?? []) io.out(`kept for pinned runs: ${kept}`)
}

/** The AWS keys a credentials reference of env or env:<PREFIX> names. */
const awsKeys = ['AWS_ACCESS_KEY_ID', 'AWS_SECRET_ACCESS_KEY', 'AWS_SESSION_TOKEN']

/**
 * The secret values deploy must never print: the AWS keys env or env:<PREFIX> names, or the one
 * variable another reference names, and the Egret key.
 */
export function secretsOf(flags: DeployFlags, seams: DeploySeams): (string | undefined)[] {
  const env = seams.env ?? readEnvironment
  const source = flags.credentials
  const prefix =
    source === 'env' ? '' : source?.startsWith('env:') === true ? source.slice(4) : undefined
  const credentials =
    source === undefined
      ? []
      : prefix === undefined
        ? [env(source)]
        : awsKeys.map((key) => env(prefix + key))
  return [...credentials, env('BAORI_EGRET_KEY')]
}

/** The Go command's answer, or the failed step it names, with every secret hidden. */
export function answered(ran: ToolResult, secrets: readonly (string | undefined)[]): GoResult {
  const result = parsed(ran)
  if (result === undefined) {
    throw deployStepFailed({
      step: 'run the deploy command',
      code: 'deploy-failed',
      said: scrub(ran.stderr.trim() || 'it printed nothing', secrets),
      recover: 'Check that Go is installed, then run baori deploy again: a rerun is safe.',
    })
  }
  if (!result.ok) {
    throw deployStepFailed({
      step: result.step,
      code: result.code,
      said: scrub(result.message, secrets),
      recover: result.recover,
    })
  }
  return result
}
