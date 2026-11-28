import { deployStepFailed } from '../../../errors/deploy/deploy-errors.js'
import type { ToolResult } from '../../build/image/run-tool.js'
import type { DeploySeams } from '../deploy-command.js'
import { redact } from './aws-redact.js'
import { answered } from '../go-result.js'
import type { Migration, PinBundle } from '../release/release-record.js'

/**
 * The answer of a Go deploy step: the one JSON result with the pin, its release-signed bundle and any migration of the
 * pinned runtime, or the pushed image, when the step gave one.
 */
export type StepAnswer = ReturnType<typeof answered> & {
  readonly pin?: string
  readonly pin_bundle?: PinBundle
  readonly schema?: Migration
  readonly pushed?: string
}

/** What the steps of one deploy share: the Go runner, how its arguments are made and the secrets to hide. */
export interface Steps {
  readonly seams: DeploySeams
  readonly args: (more: readonly string[], withPolicy: boolean) => string[]
  readonly secrets: readonly (string | undefined)[]
}

/** Runs one Go deploy step and gives its answer, or the failed step it names, with every secret hidden. */
export async function step(
  steps: Steps,
  more: readonly string[],
  withPolicy = false,
): Promise<StepAnswer> {
  const run = steps.seams.runDeploy
  if (run === undefined) throw new Error('no deploy runner')
  const ran = await run(steps.args(more, withPolicy))
  const hidden: ToolResult = {
    ...ran,
    stdout: redact(ran.stdout, steps.secrets),
    stderr: redact(ran.stderr, steps.secrets),
  }
  return answered(hidden, steps.secrets)
}

/** A step of the agent image that failed, said with the secrets hidden. */
export function failed(
  steps: Steps,
  named: { readonly step: string; readonly code: string },
  error: unknown,
): Error {
  return deployStepFailed({
    ...named,
    said: redact(error instanceof Error ? error.message : String(error), steps.secrets),
    recover: 'Nothing was deployed; fix the cause and run baori deploy again: a rerun is safe.',
  })
}

/** The keys of the signed payload's optional map that bind the run database migration of the pinned runtime. */
export const migrationLevelKey = 'baori.migration-level'
export const migrationBreakingKey = 'baori.migration-breaking'

/**
 * The simple-signing payload the customer signs: repository, digest and the runtime digest the image is FROM, and the
 * pinned runtime's migration level and breaking marker when the pin names them, so a rollback finds a dropped marker.
 */
export function payloadWithRuntime(
  image: { readonly repository: string; readonly digest: string },
  runtime: string,
  migration?: Migration,
): string {
  const bound =
    migration === undefined
      ? {}
      : {
          [migrationLevelKey]: String(migration.level),
          [migrationBreakingKey]: String(migration.breaking),
        }
  return JSON.stringify({
    critical: {
      identity: { 'docker-reference': image.repository },
      image: { 'docker-manifest-digest': image.digest },
      type: 'cosign container image signature',
    },
    optional: { 'baori.runtime-digest': runtime, ...bound },
  })
}
