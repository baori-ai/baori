/**
 * What the environments file says about baori release --env (I23). With a file, --env names a listed environment or
 * one a {match} route can make. Production, prod, live and any environment with production rules take a strict
 * signature: a test key for them is refused with signer-strict-test-key before anything is built or signed.
 */
import type { EnvironmentsDoc } from '@baori/contract'

import { badFlag } from '../errors/cli.js'
import { signerStrictTestKey } from '../seams/signer-errors.js'
import type { SignerScope } from '../seams/signer.js'
import { environmentsPath, readEnvironmentsFile } from './load.js'
import { fitsTarget, isReserved } from './names.js'

const usage = 'baori release [--image] [--sign test|strict] [--env <name>] [--ci]'

const listed = (doc: EnvironmentsDoc, name: string): boolean =>
  name in doc.environments || (doc.routes ?? []).some((route) => fitsTarget(route.to, name))

/** True when an environment takes production rules: a reserved name, or listed with production rules. */
const isProduction = (doc: EnvironmentsDoc | undefined, name: string): boolean =>
  isReserved(name) || doc?.environments[name]?.rules === 'production'

/** Checks the environment of a release against the environments file and the signer scope. */
export async function checkReleaseEnvironment(
  root: string,
  flags: { readonly environment: string; readonly sign: SignerScope },
): Promise<void> {
  const doc = await readEnvironmentsFile(root)
  if (doc !== undefined && !listed(doc, flags.environment))
    throw badFlag(
      `--env names ${flags.environment}, which ${environmentsPath} neither lists nor routes to. Add it there or name a listed environment`,
      usage,
    )
  if (flags.sign === 'test' && isProduction(doc, flags.environment)) throw signerStrictTestKey()
}
