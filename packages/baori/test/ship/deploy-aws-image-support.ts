import assert from 'node:assert/strict'
import { mkdirSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import type { SignImage } from '../../src/cli/build/image/cosign.js'
import type { BuildImage } from '../../src/cli/build/image/docker.js'
import type { RunTool } from '../../src/cli/build/image/run-tool.js'
import type { DeploySeams, RunDeploy } from '../../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../../src/cli/deploy/deploy-flags.js'
import {
  address,
  answer,
  keyBody,
  pemOf,
  localId,
  pin,
  pinBundle,
  pushed,
  repository,
  type Kit,
  type Options,
} from './deploy-aws-image-facts.js'
import { fakePresence, project, runtime, seen, type Project } from './first-policy-support.js'

const flagOf = (args: readonly string[], name: string): string => args[args.indexOf(name) + 1] ?? ''

interface Said {
  stdout: string
  stderr: string
  code: number
}

function pushFailed(says: string): Said {
  const line = {
    ok: false,
    step: 'push',
    code: 'push-failed',
    message: says,
    recover: 'Run it again.',
  }
  return { stdout: `${JSON.stringify(line)}\n`, stderr: says, code: 1 }
}

/** A Go deploy that records every call by step, and answers pin, pushed or ok. */
function goFake(self: Kit, options: Options): RunDeploy {
  return (args) => {
    self.go.push(args)
    if (args.includes('--print-pin')) {
      self.events.push('print-pin')
      return Promise.resolve(answer({ pin, pin_bundle: pinBundle }))
    }
    if (args.includes('--push')) {
      self.events.push('push')
      return Promise.resolve(
        options.pushSays === undefined ? answer({ pushed }) : pushFailed(options.pushSays),
      )
    }
    self.events.push('deploy')
    self.files.push({
      payload: flagOf(args, '--image-payload'),
      signature: flagOf(args, '--image-signature'),
      image: flagOf(args, '--image'),
      key: flagOf(args, '--image-key'),
    })
    options.onDeploy?.(self)
    return Promise.resolve(answer({}))
  }
}

function toolFake(self: Kit, options: Options): RunTool {
  return (name) => {
    const missing =
      (name === 'docker' && options.docker === false) ||
      (name === 'cosign' && options.cosign === false)
    self.events.push(`tool:${name}`)
    return missing
      ? Promise.reject(new Error(`${name} is not on your PATH`))
      : Promise.resolve({ stdout: '', stderr: '', code: 0 })
  }
}

function seamsOf(self: Kit, options: Options): DeploySeams {
  const saw = seen()
  const buildImage: BuildImage = (request) => {
    self.events.push('build')
    self.builds.push({
      dockerfile: request.dockerfileText,
      context: readdirSync(request.contextDir, { recursive: true }).join(','),
    })
    return Promise.resolve({ tag: request.tag, digest: localId, bytes: 1024 })
  }
  const signImage: SignImage = (request) => {
    self.events.push('sign')
    if (options.signFails !== undefined) return Promise.reject(new Error(options.signFails))
    self.signed.push({ payload: request.digest, keyPath: request.keyPath })
    return Promise.resolve('{"base64Signature":"c2lnbmF0dXJl"}')
  }
  return {
    ...fakePresence(saw),
    runDeploy: goFake(self, options),
    buildImage,
    signImage,
    tool: toolFake(self, options),
    fetch: runtime(saw, 201),
    env: (name) => (name === 'BAORI_AWS_BASE_IMAGE' ? repository : undefined),
  }
}

function projectOnDisk(): { p: Project; keyPath: string } {
  const p = project()
  mkdirSync(join(p.root, '.baori/plans'), { recursive: true })
  writeFileSync(join(p.root, '.baori/entries.json'), '{}')
  writeFileSync(join(p.root, '.baori/tools.json'), '{}')
  const keyPath = join(p.root, 'cosign.key')
  writeFileSync(keyPath, `${pemOf(keyBody)}\n`)
  writeFileSync(join(p.root, 'cosign.pub'), 'public')
  return { p, keyPath }
}

/** A project on disk, a key pair, and fake seams that record what ran, in order. */
export function kit(options: Options = {}): Kit {
  const { p, keyPath } = projectOnDisk()
  const target = options.target ?? 'aws'
  const flags = deployFlagsOf([
    '--target',
    target,
    '--to',
    address,
    '--presence-key',
    p.keyFile,
    ...(target === 'server'
      ? ['--state', join(p.root, 'state.json')]
      : ['--account', '123456789012', '--region', 'eu-west-3']),
    '--sign-key',
    keyPath,
  ])
  const self = {
    p,
    events: [],
    go: [],
    builds: [],
    signed: [],
    files: [],
    flags,
    keyPath,
  } as unknown as {
    -readonly [K in keyof Kit]: Kit[K]
  }
  self.seams = seamsOf(self, options)
  return self
}

export const nothingHappened = (k: Kit): void => {
  assert.deepEqual(k.go, [])
  assert.deepEqual(k.builds, [])
  assert.deepEqual(k.signed, [])
}
