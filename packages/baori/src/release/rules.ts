/**
 * The C8 rules a release passes before anything is signed or written: previous is null only at sequence 1; each
 * platform once in targets; exactly one of source_build or targets; every sentence, check name, host, approval who and
 * source.repository passes the personal-data scanner; the document matches C8 and is at most 1 MiB.
 */
import { checkRelease, type Release } from '@baori/contract'

import type { Scanner } from '../seams/scrub.js'
import {
  releaseC8PersonalData,
  releaseC8PlatformTwice,
  releaseC8Previous,
  releaseC8TargetChoice,
} from '../seams/errors.js'
import { releaseCheckFailed, releaseTooLarge } from './release-errors.js'

/** The most bytes a release document may hold. */
export const MAX_RELEASE_BYTES: number = 1024 * 1024

/** One text the scanner reads and where it sits, named without its content. */
interface Scanned {
  readonly where: string
  readonly text: string
}

type Agent = Release['projection']['agents'][number]

const agentTexts = (agent: Agent): Scanned[] => {
  const of = `agent ${agent.name}`
  return [
    { where: `${of} job`, text: agent.job.text },
    ...(agent.success === undefined ? [] : [{ where: `${of} success`, text: agent.success.text }]),
    ...agent.never.map((line, at) => ({
      where: `${of} never line ${String(at + 1)}`,
      text: line.text,
    })),
    ...agent.hosts.map((host, at) => ({ where: `${of} host ${String(at + 1)}`, text: host })),
    ...agent.approvals.map((one) => ({ where: `${of} approval ${one.step}`, text: one.who })),
  ]
}

/** Every text of a release the personal-data scanner reads. */
export function scannedTexts(release: Release): readonly Scanned[] {
  return [
    ...release.projection.agents.flatMap(agentTexts),
    ...release.gate.checks.map((check, at) => ({
      where: `gate check ${String(at + 1)}`,
      text: check.name,
    })),
    ...(release.source.repository === undefined
      ? []
      : [{ where: 'source.repository', text: release.source.repository }]),
  ]
}

const checkChain = (release: Release): void => {
  const first = release.sequence === 1
  if (first !== (release.previous === null)) throw releaseC8Previous(release.sequence)
}

const checkTargets = (release: Release): void => {
  const targets = release.targets ?? []
  if (targets.length > 0 === (release.source_build !== undefined)) throw releaseC8TargetChoice()
  const seen = new Set<string>()
  for (const { platform } of targets) {
    if (seen.has(platform)) throw releaseC8PlatformTwice(platform)
    seen.add(platform)
  }
}

const checkPersonalData = (release: Release, scanner: Scanner): void => {
  for (const { where, text } of scannedTexts(release)) {
    const found = scanner(text).kinds.filter((kind) => kind.count > 0)
    if (found.length > 0) throw releaseC8PersonalData(where, found)
  }
}

const checkShape = (release: Release, bytes: Uint8Array): void => {
  if (bytes.length > MAX_RELEASE_BYTES) throw releaseTooLarge(bytes.length)
  const checked = checkRelease(release)
  if (!checked.ok) {
    const where = checked.problems.map((problem) => problem.path).join(', ')
    throw releaseCheckFailed(`release.json does not match C8 at ${where}`)
  }
}

/** Refuses a release that breaks a C8 rule, before anything is signed or written. */
export function checkRules(release: Release, bytes: Uint8Array, scanner: Scanner): void {
  checkChain(release)
  checkTargets(release)
  checkPersonalData(release, scanner)
  checkShape(release, bytes)
}
