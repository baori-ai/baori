/**
 * Who and what a release is: the pinned project from .baori/pinned/project.json (created once and committed), the
 * trust policy the person signs under from .baori/trust/trust-policy.json (git-ignored, written by Egret's client),
 * and the trusted keys it lists. Each file is read here and nowhere else in the release.
 */
import { createPublicKey } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'

import { readProject, readTrustPolicy, type Release } from '@baori/contract'
import { digestOf, schemeOfAlgorithm, type PublicKeyRef } from '@baori/contract/signing'

import { releaseInputBroken, releaseNoTrustPolicy } from './release-errors.js'
import { ulidOf } from './ulid.js'

/** The pinned project file, committed. */
export const projectPath = '.baori/pinned/project.json'

/** The person's local signed trust policy: the exact payload bytes. */
const trustPolicyPath = '.baori/trust/trust-policy.json'

/** What creating the project file needs: the clock, ten random bytes and where to say it was made. */
export interface Creating {
  readonly clock: () => Date
  readonly random: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

const bytesOf = (root: string, path: string): Buffer | undefined => {
  try {
    return readFileSync(join(root, path))
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw releaseInputBroken(path, 'it is not readable')
  }
}

const jsonOf = (bytes: Buffer, path: string): unknown => {
  try {
    return JSON.parse(bytes.toString('utf8'))
  } catch {
    throw releaseInputBroken(path, 'it is not JSON')
  }
}

/** A release name from a project name: lowercase letters, digits, underscore, dot and hyphen, a letter first. */
export function nameOf(text: string): string {
  const name = text
    .toLowerCase()
    .replace(/[^a-z0-9_.-]+/gu, '-')
    .replace(/^[^a-z]+/u, '')
    .slice(0, 63)
  if (name === '') throw releaseInputBroken(projectPath, 'its name holds no letter')
  return name
}

const packageName = (root: string): string => {
  const bytes = bytesOf(root, 'package.json')
  const named =
    bytes === undefined ? undefined : (jsonOf(bytes, 'package.json') as { name?: unknown })
  const name = typeof named?.name === 'string' ? named.name.replace(/^@[^/]+\//u, '') : ''
  return name === '' ? basename(root) : name
}

const created = (root: string, creating: Creating): Release['project'] => {
  const project = {
    id: `P-${ulidOf(creating.clock().getTime(), creating.random(10))}`,
    name: nameOf(packageName(root)),
  }
  const file = join(root, projectPath)
  mkdirSync(dirname(file), { recursive: true })
  writeFileSync(file, `${JSON.stringify(project, null, 2)}\n`, { flag: 'wx' })
  creating.say(
    `Created ${projectPath} for this project. Commit it, so every release names the same project.`,
  )
  return project
}

const held = (root: string): Release['project'] | undefined => {
  const bytes = bytesOf(root, projectPath)
  if (bytes === undefined) return undefined
  const read = readProject(jsonOf(bytes, projectPath))
  if (!read.ok) throw releaseInputBroken(projectPath, 'it does not match the project schema')
  return { id: read.value.id, name: nameOf(read.value.name) }
}

/** The pinned project, created once when the file is missing. */
export function pinnedProject(root: string, creating: Creating): Release['project'] {
  return held(root) ?? created(root, creating)
}

/** The project's name as a release would name it, creating nothing: the pinned one, else its package's. */
export const projectNameOf = (root: string): string => held(root)?.name ?? nameOf(packageName(root))

/** The local trust policy: the digest of its exact bytes and the keys it trusts. */
export interface LocalPolicy {
  readonly digest: string
  readonly keys: readonly PublicKeyRef[]
}

const pemOf = (base64: string): string =>
  `-----BEGIN PUBLIC KEY-----\n${(base64.match(/.{1,64}/gu) ?? []).join('\n')}\n-----END PUBLIC KEY-----\n`

/** The PEM of a policy key, refused by the policy file's name when its public key is not one. */
const checkedPem = (keyid: string, base64: string): string => {
  const pem = pemOf(base64)
  try {
    createPublicKey(pem)
    return pem
  } catch {
    throw releaseInputBroken(trustPolicyPath, `the public key of ${keyid} is not a key`)
  }
}

/** Reads the trust policy the release is signed under. Refuses release-no-trust-policy when it is missing. */
export function localPolicy(root: string): LocalPolicy {
  const bytes = bytesOf(root, trustPolicyPath)
  if (bytes === undefined) throw releaseNoTrustPolicy()
  const read = readTrustPolicy(jsonOf(bytes, trustPolicyPath))
  if (!read.ok)
    throw releaseInputBroken(trustPolicyPath, 'it does not match the trust policy schema')
  const keys = read.value.keys.flatMap((key) => {
    const scheme = schemeOfAlgorithm(key.algorithm)
    return scheme === undefined
      ? []
      : [{ keyid: key.key_id, scheme, publicKeyPem: checkedPem(key.key_id, key.public_key) }]
  })
  return { digest: digestOf(bytes), keys }
}
