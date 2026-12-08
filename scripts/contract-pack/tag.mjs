// The tag contract:pack packs for (AF-D164): before launch only a release candidate contract-v1.0.0-rc.<N> cut from
// main; after launch contract-v<version>.
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** The version every contract carries before launch. */
const PRE_LAUNCH_VERSION = '1.0.0'

const RC_TAG = /^contract-v1\.0\.0-rc\.([1-9][0-9]*)$/

/** Whether the contract is still pre-launch: the PRE_LAUNCH switch of the version guard, on unless it reads false. */
export const preLaunchOf = (root) => {
  const guard = join(root, 'packages/contract/src/pinning/schema-versions.ts')
  if (!existsSync(guard)) return true
  return !/export const PRE_LAUNCH = false\b/.test(readFileSync(guard, 'utf8'))
}

/**
 * The packages the contract pin path packs, held at 1.0.0 while preLaunchOf says pre-launch: the paqad chain never
 * bumps them and npm-release never checks, packs or publishes them (AF-D164, D-01M7WS5T4Q9PM1JPT92MCNRVFZ). The only
 * copy of this list; at launch the PRE_LAUNCH switch alone returns them to the normal release rules.
 */
export const HELD_PACKAGES = Object.freeze([
  'packages/contract',
  'packages/view',
  'packages/tokens',
])

/** Whether the package in `dir` (packages/<name>) is held at 1.0.0 for this pre-launch state. */
export const isHeld = (dir, preLaunch) => preLaunch && HELD_PACKAGES.includes(dir)

/**
 * The tag to pack for. Before launch only contract-v1.0.0-rc.<N> (N from 1, no leading zero) over package version
 * 1.0.0; after launch contract-v<version>, the old rule.
 */
export const tagFor = ({ version, wanted, preLaunch }) => {
  if (!preLaunch) {
    const tag = `contract-v${version}`
    if (wanted !== undefined && wanted !== tag) {
      throw new Error(`the tag is ${wanted} but the packages are ${tag}`)
    }
    return tag
  }
  if (version !== PRE_LAUNCH_VERSION) {
    throw new Error(
      `the packages are ${version}, but before launch every contract stays at ${PRE_LAUNCH_VERSION}: set the version back to ${PRE_LAUNCH_VERSION}`,
    )
  }
  if (wanted === undefined) {
    throw new Error('before launch name the release candidate: --tag contract-v1.0.0-rc.<N>')
  }
  if (!RC_TAG.test(wanted)) {
    throw new Error(
      `${wanted} is not a release candidate: before launch the tag is contract-v1.0.0-rc.<N>, N a whole number from 1 with no leading zero`,
    )
  }
  return wanted
}

/** Refuses to pack a commit that is not on main: a release candidate is cut from main (Egret checks it is an ancestor). */
export const checkOnMain = (root, tag) => {
  try {
    execFileSync('git', ['-C', root, 'merge-base', '--is-ancestor', 'HEAD', 'origin/main'], {
      stdio: 'ignore',
    })
  } catch {
    throw new Error(
      `${tag} must be cut from main: HEAD is not an ancestor of origin/main. Check out main and pack again`,
    )
  }
}
