import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import type { SignImage } from '../../packages/baori/src/cli/build/image/cosign.js'
import type { BuildImage } from '../../packages/baori/src/cli/build/image/docker.js'
import type { DeploySeams, RunDeploy } from '../../packages/baori/src/cli/deploy/deploy-command.js'
import type { Migration } from '../../packages/baori/src/cli/deploy/release/release-record.js'
import { main, type CliSeams } from '../../packages/baori/src/cli/main.js'
import {
  address,
  answer,
  firstPolicyFakes,
  localId,
  project,
  refused,
  type Project,
} from './fakes.js'

/** The flags each cloud reads beside --target, as runtime/cmd/deploy takes them (clouds.go). */
export const cloudFlags: Readonly<Record<string, readonly string[]>> = {
  aws: ['--account', '123456789012', '--region', 'eu-west-3', '--credentials', 'env:SANDBOX_'],
  azure: ['--region', 'westeurope', '--credentials', 'env:SANDBOX_'],
  gcp: ['--account', 'my-project', '--region', 'europe-west1', '--credentials', 'env:SANDBOX_'],
  digitalocean: ['--region', 'ams3', '--credentials', 'env:SANDBOX_'],
}

/** The repository each cloud's base image variable names, in that cloud's own registry. */
export const repositories: Readonly<Record<string, string>> = {
  aws: '123456789012.dkr.ecr.eu-west-3.amazonaws.com/my-agent',
  azure: 'baori0123456789ab.azurecr.io/my-agent',
  gcp: 'europe-west1-docker.pkg.dev/my-project/baori/my-agent',
  digitalocean: 'registry.digitalocean.com/my-registry/my-agent',
}

const baseVariables: Readonly<Record<string, string>> = {
  aws: 'BAORI_AWS_BASE_IMAGE',
  azure: 'BAORI_AZURE_BASE_IMAGE',
  gcp: 'BAORI_GCP_BASE_IMAGE',
  digitalocean: 'BAORI_DIGITALOCEAN_BASE_IMAGE',
}

/** A fake credential value under the SANDBOX_ prefix, which must never be printed. */
export const planted = 'fake-cloud-secret-value'

export const hexDigest = (n: number): string => `sha256:${n.toString(16).repeat(64)}`

/** What the fake Go deploy is told to answer: the runtime digest it pins, any migration, and a failing rollback. */
export interface Answers {
  runtime: number
  schema?: Migration
  rollbackFails?: boolean
  /** A refusal the Go deploy gives at its first step, echoing what it was given. */
  refusal?: string
}

/** A cloud deploy run through the real baori CLI, with only the Go deploy, docker, cosign and the runtime faked. */
export interface CloudKit {
  readonly p: Project
  readonly target: string
  readonly go: string[][]
  readonly events: string[]
  readonly payloads: string[]
  readonly answers: Answers
  readonly keyPath: string
  readonly seams: CliSeams & DeploySeams
  readonly deploy: (...more: string[]) => Promise<number>
  /** baori rollback --target with the cloud's flags and --sign-key, plus any more flags. */
  readonly rollback: (...more: string[]) => Promise<number>
}

const flagOf = (args: readonly string[], name: string): string =>
  args.includes(name) ? (args[args.indexOf(name) + 1] ?? '') : ''

/** The Go deploy at its process boundary: answers --print-pin, --push, --image and --rollback-kept as Go does. */
function goAt(kit: CloudKit): RunDeploy {
  const repository = repositories[kit.target] ?? ''
  let pushes = 0
  return (args) => {
    kit.go.push([...args])
    if (kit.answers.refusal !== undefined) return Promise.resolve(refused(kit.answers.refusal))
    const pin = `${repository}@${hexDigest(kit.answers.runtime)}`
    if (args.includes('--print-pin')) {
      kit.events.push('print-pin')
      const bundle = { image: pin, payload: 'ZmFrZS1waW4=', signature: 'ZmFrZS1zaWc=' }
      return Promise.resolve(answer({ pin, pin_bundle: bundle, schema: kit.answers.schema }))
    }
    if (args.includes('--push')) {
      kit.events.push('push')
      pushes += 1
      return Promise.resolve(answer({ pushed: `${repository}@${hexDigest(pushes)}` }))
    }
    if (args.includes('--rollback-kept')) {
      kit.events.push('rollback')
      if (kit.answers.rollbackFails === true) return Promise.reject(new Error('interrupted'))
      const digest = flagOf(args, '--rollback-digest')
      return Promise.resolve(answer({ step: 'roll back to a kept release', digest }))
    }
    kit.events.push('deploy')
    kit.payloads.push(readFileSync(flagOf(args, '--image-payload'), 'utf8'))
    return Promise.resolve(answer({ digest: flagOf(args, '--image').split('@')[1] }))
  }
}

function seamsOf(kit: CloudKit): CliSeams & DeploySeams {
  const buildImage: BuildImage = (request) => {
    kit.events.push('build')
    return Promise.resolve({ tag: request.tag, digest: localId, bytes: 1024 })
  }
  const signImage: SignImage = () => {
    kit.events.push('sign')
    return Promise.resolve('{"base64Signature":"ZmFrZS1zaWduYXR1cmU="}')
  }
  const env: Record<string, string> = {
    [baseVariables[kit.target] ?? '']: repositories[kit.target] ?? '',
    SANDBOX_AZURE_CLIENT_SECRET: planted,
    SANDBOX_GOOGLE_SERVICE_ACCOUNT_KEY: planted,
    SANDBOX_DIGITALOCEAN_ACCESS_TOKEN: planted,
    SANDBOX_AWS_SECRET_ACCESS_KEY: planted,
  }
  return {
    ...firstPolicyFakes(),
    buildGuard: () => Promise.reject(new Error('no guard is built by deploy')),
    runDeploy: goAt(kit),
    buildImage,
    signImage,
    tool: () => Promise.resolve({ stdout: '', stderr: '', code: 0 }),
    env: (name) => env[name],
  }
}

/** A project with a cosign key pair and the cloud's flags, deployed through baori's own main. */
export function cloudKit(target: string, answers: Answers = { runtime: 10 }): CloudKit {
  const p = project()
  mkdirSync(join(p.root, '.baori/plans'), { recursive: true })
  writeFileSync(join(p.root, '.baori/entries.json'), '{}')
  writeFileSync(join(p.root, '.baori/tools.json'), '{}')
  const keyPath = join(p.root, 'cosign.key')
  writeFileSync(keyPath, 'fake-cosign-private-key\n')
  writeFileSync(join(p.root, 'cosign.pub'), 'fake-customer-public-key\n')
  const kit = { p, target, go: [], events: [], payloads: [], answers, keyPath } as unknown as {
    -readonly [K in keyof CloudKit]: CloudKit[K]
  }
  kit.seams = seamsOf(kit)
  const base = ['--target', target, ...(cloudFlags[target] ?? []), '--sign-key', keyPath]
  kit.deploy = (...more) =>
    main(
      ['deploy', ...base, '--to', address, '--presence-key', p.keyFile, ...more],
      p.io,
      kit.seams,
    )
  kit.rollback = (...more) => main(['rollback', ...base, ...more], p.io, kit.seams)
  return kit
}

/** Every line the run printed, out and err. */
export const printed = (kit: CloudKit): string => [...kit.p.io.lines, ...kit.p.io.errors].join('\n')
