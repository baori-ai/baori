import assert from 'node:assert/strict'
import { cpSync, existsSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkPlan, type Models, type Plan } from '@baori/contract'

import { buildProject } from '../src/cli/build/build-project.js'
import { main } from '../src/cli/main.js'
import { BuildError } from '../src/errors/BuildError.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'
import { pointAtSource } from './make/project.js'
import { shopRoot } from './model-support.js'

const skillFile = 'app/support/skills/writing-refund-replies/SKILL.md'
const skill = 'writing-refund-replies@1.0.0'

/** Runs a body in a copy of the Acme Shop app, with no plan built yet. */
const inShop = (body: (root: string) => Promise<void>): Promise<void> =>
  within({}, async (root) => {
    const left = ['.baori', 'storage', 'node_modules', 'tests']
    for (const name of ['app', 'config', 'entries', 'knowledge', 'baori.config.ts', 'package.json'])
      cpSync(join(shopRoot, name), join(root, name), {
        recursive: true,
        filter: (from) => !left.some((one) => from.endsWith(`/${one}`)),
      })
    writeFileSync(join(root, '.gitignore'), readFileSync(join(shopRoot, '..', '.gitignore')))
    pointAtSource(root)
    await body(root)
  })

const jsonAt = (root: string, file: string): unknown =>
  JSON.parse(readFileSync(join(root, file), 'utf8'))

const change = (root: string, file: string, [from, to]: readonly [string, string]): void => {
  const text = readFileSync(join(root, file), 'utf8')
  assert.ok(text.includes(from))
  writeFileSync(join(root, file), text.replace(from, to))
}

async function refusal(root: string): Promise<BuildError> {
  try {
    await buildProject(root)
  } catch (error) {
    assert.ok(error instanceof BuildError, String(error))
    return error
  }
  throw new Error('the build was not refused')
}

void test('AC-128: Acme Shop builds, and the text of the skill its step names stands before the prompt', () =>
  inShop(async (root) => {
    await buildProject(root)
    const { prompts } = jsonAt(root, '.baori/models.json') as Models
    const body = readFileSync(join(root, skillFile), 'utf8').split('---\n').at(-1)?.trim() ?? ''
    const prompt = readFileSync(join(root, 'app/support/prompts/draft-refund-reply.md'), 'utf8')
    assert.match(body, /^# Writing refund replies/u)
    assert.equal(prompts['draft-refund-reply'], `${body}\n\n${prompt}`)
    assert.doesNotMatch(prompts['classify-ticket'] ?? '', /refund replies/u)
    const plan = jsonAt(root, '.baori/plans/refund.json') as Plan
    assert.ok(checkPlan(plan).ok)
    const text = JSON.stringify(plan)
    assert.ok(text.includes(`"skill":"${skill}"`))
    assert.ok(!text.includes('Writing refund replies'))
  }))

void test('AC-128: another version, or no file, stops the build and names the skill, and no plan is written', () =>
  inShop(async (root) => {
    change(root, skillFile, ["version: '1.0.0'", "version: '1.1.0'"])
    const other = await refusal(root)
    assert.equal(other.code, 'skill-other-version')
    assert.match(other.message, /writing-refund-replies@1\.0\.0 .* is version 1\.1\.0/u)
    rmSync(join(root, skillFile))
    const missing = await refusal(root)
    assert.equal(missing.code, 'skill-missing')
    assert.match(missing.message, /refund names the skill writing-refund-replies@1\.0\.0/u)
    assert.ok(!existsSync(join(root, '.baori/plans')))
  }))

void test('AC-128: a missing skill stops the build of a project with no models too', () =>
  inShop(async (root) => {
    rmSync(join(root, 'config/models.ts'))
    rmSync(join(root, skillFile))
    assert.equal((await refusal(root)).code, 'skill-missing')
  }))

void test('AC-128: a skill file the build cannot trust to be the named one is refused with its reason', () =>
  inShop(async (root) => {
    const whole = readFileSync(join(root, skillFile), 'utf8')
    const broken: readonly (readonly [string, RegExp])[] = [
      ['# Only text\n', /does not start with a --- block/u],
      ['---\nname: [\n---\ntext\n', /does not parse as YAML/u],
      [whole.replace('name: writing', 'name: other'), /its name is not writing-refund-replies/u],
      [whole.replace("'1.0.0'", '1'), /no metadata\.version in quotes/u],
      [whole.slice(0, whole.indexOf('# Writing')), /holds no text/u],
    ]
    for (const [text, said] of broken) {
      writeFileSync(join(root, skillFile), text)
      const error = await refusal(root)
      assert.equal(error.code, 'skill-unreadable')
      assert.match(error.message, said)
    }
  }))

void test('AC-128: a skill named with no version, or with a path for a name, is refused', () =>
  inShop(async (root) => {
    const manifest = 'app/support/agents/refund/agent.yaml'
    change(root, manifest, [skill, 'writing-refund-replies'])
    assert.equal((await refusal(root)).code, 'skill-bad-reference')
    change(root, manifest, ['skill: writing-refund-replies', "skill: '../../secret@1.0.0'"])
    assert.equal((await refusal(root)).code, 'skill-bad-reference')
  }))

void test('AC-128: a skill as make:skill writes it builds with the step that names it', () =>
  inShop(async (root) => {
    const io = keep(root)
    assert.equal(await main(['make:skill', 'short-replies', '--module', 'support'], io), 0)
    assert.ok(io.lines.includes('  skill: short-replies@1.0.0'))
    change(root, 'app/support/agents/refund/agent.yaml', [skill, 'short-replies@1.0.0'])
    await buildProject(root)
    const { prompts } = jsonAt(root, '.baori/models.json') as Models
    assert.match(prompts['draft-refund-reply'] ?? '', /^# Short replies\n/u)
  }))
