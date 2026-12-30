/**
 * The environment of a release that names none (I23): the one the environments file routes the checked out branch or
 * tag to. A branch never leads to production, a name another branch resolves to is refused, and so is a checkout on
 * no branch and no tag. With no environments file nothing is resolved.
 */
import type { EnvironmentsDoc } from '@baori/contract'

import { refsAt, type Refs } from '../release/source/refs.js'
import { readEnvironmentsFile } from './load.js'
import { EnvironmentsRefusal } from './names.js'
import { resolveBranches, resolveRef, type RefKind } from './resolve.js'

/** An environment and the branch or tag that led to it. */
export interface CurrentEnvironment {
  readonly name: string
  readonly kind: RefKind
  readonly ref: string
}

const nameIt = 'name the environment with --env'

function refuseClash(doc: EnvironmentsDoc, branch: string, refs: Refs): void {
  const others = refs.branches().filter((one) => one !== branch)
  const result = resolveBranches(doc, [...others, branch]).get(branch)
  if (result === undefined || 'name' in result) return
  throw new EnvironmentsRefusal(
    result.code,
    'Two branches lead to one environment.',
    result.next_step,
  )
}

function ofBranch(doc: EnvironmentsDoc, branch: string, refs: Refs): CurrentEnvironment {
  const { name } = resolveRef(doc, 'branch', branch)
  refuseClash(doc, branch, refs)
  return { name, kind: 'branch', ref: branch }
}

function ofTags(doc: EnvironmentsDoc, tags: readonly string[]): CurrentEnvironment {
  const [first, ...others] = tags
  if (first === undefined)
    throw new EnvironmentsRefusal(
      'environment_no_ref',
      'This checkout is on no branch and no tag, so its environment cannot be told.',
      `Check out a branch or a tag, or ${nameIt}.`,
    )
  const resolved = resolveRef(doc, 'tag', first)
  if (others.some((tag) => resolveRef(doc, 'tag', tag).name !== resolved.name))
    throw new EnvironmentsRefusal(
      'environment_many_tags',
      `This commit has the tags ${tags.join(', ')}, and they lead to more than one environment.`,
      `Take the tag away that should not count, or ${nameIt}.`,
    )
  return { name: resolved.name, kind: 'tag', ref: first }
}

/** The environment of the checked out branch, or of the tag when the checkout is on no branch. */
export async function currentEnvironment(
  root: string,
  refs: Refs = refsAt(root),
): Promise<CurrentEnvironment | undefined> {
  const doc = await readEnvironmentsFile(root)
  if (doc === undefined) return undefined
  const branch = refs.branch()
  return branch === undefined ? ofTags(doc, refs.tags()) : ofBranch(doc, branch, refs)
}
