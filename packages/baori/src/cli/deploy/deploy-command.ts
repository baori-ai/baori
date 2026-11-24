import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import {
  deployAwsState,
  deployCosignFailed,
  deployFlagForTarget,
  deployKeyUnset,
  deployNoTarget,
  deployPayloadDigest,
  deploySignatureUnreadable,
  deployTagOnly,
  deployUnsigned,
  deployWrongKey,
} from '../../errors/deploy/deploy-errors.js'
import { cosignVerify, type SignatureForm, type VerifyImage } from '../build/image/cosign.js'
import { runTool, type ToolResult } from '../build/image/run-tool.js'
import type { Io } from '../io.js'
import { answered, report, secretsOf } from './go-result.js'
import { isPinned, signatureOf } from '../ship/simple-signing.js'
import type { DeployFlags } from './deploy-flags.js'

/** How the Go deploy command (runtime/cmd/deploy) is run: its arguments, giving its output. */
export type RunDeploy = (args: readonly string[]) => Promise<ToolResult>

const runtimeFolder = fileURLToPath(new URL('../../../../../runtime', import.meta.url))

/** The real seam: go run ./cmd/deploy in Baori's runtime folder. */
export const goDeploy: RunDeploy = (args) =>
  runTool('go', { args: ['run', './cmd/deploy', ...args], cwd: runtimeFolder })

/** The seams baori deploy runs through: the Go command, the cosign check and the environment. */
export interface DeploySeams {
  readonly runDeploy?: RunDeploy
  readonly verifyImage?: VerifyImage
  readonly env?: ((name: string) => string | undefined) | undefined
}

const readable = (path: string | undefined): string =>
  path !== undefined && existsSync(path) ? readFileSync(path, 'utf8') : ''

interface Checked {
  readonly payload: string
  readonly signature: string
}

/** The digest the simple-signing payload names, or undefined when it is not such a payload. */
function signedDigest(payload: string): string | undefined {
  try {
    const parsed = JSON.parse(payload) as {
      critical?: { image?: { 'docker-manifest-digest'?: unknown } }
    }
    const digest = parsed.critical?.image?.['docker-manifest-digest']
    return typeof digest === 'string' ? digest : undefined
  } catch {
    return undefined
  }
}

/**
 * The form of the signature file: the cosign bundle baori ship writes, or a plain base64 signature
 * made before the bundle became the one format; undefined when it is neither.
 */
function formOf(signature: string): SignatureForm | undefined {
  const trimmed = signature.trim()
  if (trimmed.startsWith('{')) {
    try {
      signatureOf(trimmed)
      return 'bundle'
    } catch {
      return undefined
    }
  }
  return /^[A-Za-z0-9+/]+={0,2}$/u.test(trimmed) ? 'base64' : undefined
}

/**
 * Checks the image before any change, naming the check that failed: the payload must name the
 * image's digest, the signature must be a bundle or a base64 signature, cosign must run, and only a
 * verify that ran and said no is a wrong key. The signature goes to the Go command as it was given,
 * for imagesig to read.
 */
async function checkImage(flags: DeployFlags, key: string, verify: VerifyImage): Promise<Checked> {
  const image = String(flags.image)
  if (!isPinned(image)) throw deployTagOnly(image)
  const payload = readable(flags.payload)
  const signature = readable(flags.signature)
  if (payload === '' || signature === '') throw deployUnsigned(image)
  if (signedDigest(payload) !== image.slice(image.indexOf('@') + 1))
    throw deployPayloadDigest(image)
  const form = formOf(signature)
  if (form === undefined) throw deploySignatureUnreadable(image)
  let verified: boolean
  try {
    verified = await verify({ digest: payload, keyPath: key, signature, form })
  } catch (error) {
    throw deployCosignFailed(error instanceof Error ? error.message : String(error))
  }
  if (!verified) throw deployWrongKey(image)
  return { payload: resolve(String(flags.payload)), signature: signature.trim() }
}

interface GoCall {
  readonly flags: DeployFlags
  readonly io: Io
  readonly key: string
  readonly signatureFile: string
  readonly payload: string
}

/** The flags only --target aws reads. */
const awsOnly = ['account', 'region'] as const

/**
 * Refuses, before anything is signed, checked or sent, the flags the target cannot take: --state
 * with aws, which keeps no local file; --account or --region missing for aws, or given to another
 * target.
 */
function checkTargetFlags(flags: DeployFlags): void {
  const target = String(flags.target)
  if (target === 'aws') {
    if (flags.state !== undefined) throw deployAwsState()
    for (const flag of awsOnly)
      if (flags[flag] === undefined) throw deployFlagForTarget(flag, target, true)
    return
  }
  for (const flag of awsOnly)
    if (flags[flag] !== undefined) throw deployFlagForTarget(flag, target, false)
}

/**
 * The Go deploy command's arguments (runtime/cmd/deploy), per target: --credentials goes through
 * unchanged, as a reference (env or env:<PREFIX> for aws), never a value; --account and --region
 * for aws; --state for server alone.
 */
function argsOf({ flags, io, key, signatureFile, payload }: GoCall): string[] {
  const args = [
    '--target',
    String(flags.target),
    '--key',
    resolve(key),
    '--environment',
    flags.environment,
  ]
  if (flags.target === 'aws')
    args.push('--account', String(flags.account), '--region', String(flags.region))
  else args.push('--state', resolve(flags.state ?? join(io.cwd, '.baori', 'deploy', 'state.json')))
  if (flags.company !== undefined) args.push('--company', flags.company)
  if (flags.credentials !== undefined) args.push('--credentials', flags.credentials)
  if (flags.rollback) return [...args, '--rollback']
  if (flags.estimate) return [...args, '--estimate']
  return [
    ...args,
    '--image',
    String(flags.image),
    '--payload',
    payload,
    '--signature',
    signatureFile,
  ]
}

/**
 * baori deploy: deploys a signed image to a target with the customer's own credentials, without
 * Egret. It refuses before any change when no key is given, the image is named by tag only, or it
 * is unsigned or signed with another key; the Go command checks the signature again. No secret is
 * printed.
 */
export async function deployCommand(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams = {},
): Promise<number> {
  if (flags.target === undefined) throw deployNoTarget()
  if (flags.key === undefined) throw deployKeyUnset()
  checkTargetFlags(flags)
  const key = flags.key
  const checked =
    flags.rollback || flags.estimate
      ? { payload: '', signature: '' }
      : await checkImage(flags, key, seams.verifyImage ?? cosignVerify)
  const scratch = mkdtempSync(join(tmpdir(), 'baori-deploy-'))
  try {
    const signatureFile = join(scratch, 'signature')
    writeFileSync(signatureFile, checked.signature)
    const ran = await (seams.runDeploy ?? goDeploy)(
      argsOf({ flags, io, key, signatureFile, payload: checked.payload }),
    )
    report(answered(ran, secretsOf(flags, seams)), flags, io)
    return 0
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
