import { appendFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { ReleaseCommandSeams } from '../../src/cli/release/release-command.js'
import type { ReleaseRun } from '../../src/release/run-release.js'
import { gitAt } from '../../src/release/source/git.js'
import { copyOf } from '../cli-support.js'
import {
  commitAll,
  emailScanner,
  fixedClock,
  kitCases,
  passing,
  sameBytes,
  testKey,
  writePolicy,
  type TestKey,
} from './release-support.js'

const ignoreLines = '.baori/*\n!.baori/pinned/\nstorage/\n.env\n'

/** A scratch project with a lockfile, a trust policy for the key and one commit. */
export interface Scratch {
  readonly root: string
  readonly key: TestKey
  readonly policy: string
  readonly drop: () => void
}

/** The pinned project every scratch project is committed with. */
export const pinned = { id: 'P-01M8A2B3C4D5E6F7G8H9J0K1M2', name: 'shop' }

const prepare = (root: string, key: TestKey): string => {
  writeFileSync(join(root, '.gitignore'), ignoreLines)
  mkdirSync(join(root, '.baori/pinned'), { recursive: true })
  writeFileSync(join(root, '.baori/pinned/project.json'), `${JSON.stringify(pinned)}\n`)
  writeFileSync(join(root, 'package-lock.json'), '{"lockfileVersion":3}\n')
  const policy = writePolicy(root, key)
  commitAll(root)
  return policy
}

/** An empty project folder with no agents, for runs whose build is faked. */
export function scratchProject(key: TestKey = testKey()): Scratch {
  const root = mkdtempSync(join(tmpdir(), 'baori-release-'))
  writeFileSync(join(root, 'package.json'), '{"name":"refund-helper","private":true}\n')
  const policy = prepare(root, key)
  return {
    root,
    key,
    policy,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const budget = '\nbudget:\n  run: { money: { amount: 0.05, currency: EUR } }\n'

/** A copy of the cli-shop project with run budgets, a lockfile, a trust policy and one commit. */
export function shopProject(key: TestKey = testKey()): Scratch {
  const copy = copyOf('cli-shop')
  for (const agent of ['app/agents/alpha', 'app/support/agents/beta'])
    appendFileSync(join(copy.root, agent, 'agent.yaml'), budget)
  const policy = prepare(copy.root, key)
  return { root: copy.root, key, policy, drop: copy.drop }
}

/** A release run over a scratch project whose build gives the plans of the refund kit case. */
export function runIn(scratch: Scratch, more: Partial<ReleaseRun> = {}): ReleaseRun {
  const lines: string[] = []
  return {
    root: scratch.root,
    scope: 'test',
    target: 'source',
    gate: () => Promise.resolve(passing),
    signer: () => Promise.resolve(scratch.key.signer),
    scanner: emailScanner,
    clock: fixedClock,
    writeDir: '.baori/ship',
    build: () => Promise.resolve({ plans: kitCases()[0]?.plans ?? [], maxImageMb: undefined }),
    image: {
      build: () => Promise.reject(new Error('no image build was expected')),
      platform: 'linux/amd64',
      warn: (line) => lines.push(line),
    },
    source: { builderImage: `sha256:${'b'.repeat(64)}`, platform: 'linux/amd64' },
    git: gitAt(scratch.root),
    random: sameBytes,
    toolVersion: '0.1.0',
    say: (line) => lines.push(line),
    ...more,
  }
}

/** The command seams over a project: a test signer, the email scanner and a passing gate. */
export function commandSeams(scratch: Scratch): ReleaseCommandSeams {
  return {
    buildGuard: () => Promise.reject(new Error('the guard build was not expected')),
    release: {
      gate: () => Promise.resolve(passing),
      signer: () => Promise.resolve(scratch.key.signer),
      scanner: emailScanner,
      clock: fixedClock,
      writeDir: '.baori/ship',
    },
    random: sameBytes,
  }
}
