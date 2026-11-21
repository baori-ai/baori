import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { parse } from 'yaml'

import {
  assertJudged,
  base,
  findingsOf,
  fixtureCases,
  inSrc,
  root,
} from './rule-support/react-rule-harness.js'

const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const COLOR = 'styling/001-no-color-literals'
const STYLE = 'styling/002-style-prop-allowlist'
const COMPONENT = 'components/001-one-component-per-file'
const NETWORK = 'state/001-network-only-in-data'
const DEPENDENCY = 'dependencies/001-allowlist-and-pins'
const MOTION = 'motion/001-motion-values-from-tokens'
const IMPORTS = 'styling/003-imports-allowed'
const SCRIPTS = [COLOR, STYLE, COMPONENT, NETWORK, DEPENDENCY, MOTION, IMPORTS]

const inView = (...folders: string[]): string[] =>
  folders.map((folder) => `${folder}/packages/view/package.json`)

void test('AC-1: every React script is registered and has pass and fail fixtures', () => {
  const map = parse(read('docs/instructions/rules/rule-script-map.yml')) as {
    rules: { scripts: { path: string }[] }[]
  }
  const registered = map.rules.flatMap((rule) => rule.scripts.map((script) => script.path))
  for (const script of SCRIPTS) {
    assert.ok(registered.includes(`${base}${script}.mjs`), script)
    assert.ok(fixtureCases(script, 'pass').size > 0, script)
    assert.ok(fixtureCases(script, 'fail').size > 0, script)
  }
})

void test('AC-9: the network script flags calls outside src/data, not there or in words', () => {
  const calls = ['Fetch', 'WindowFetch', 'GlobalFetch', 'Source', 'Socket']
  const hidden = ['CastFetch', 'KeyFetch', 'CastSocket', 'ParenFetch', 'Request', 'WindowRequest']
  const beacons = ['Beacon', 'WindowBeacon', 'CastBeacon']
  assertJudged(
    NETWORK,
    inSrc(
      ...calls.flatMap((name) => [`${name}.tsx`, `use${name}.ts`]),
      ...[...hidden, ...beacons].map((name) => `${name}.tsx`),
    ),
    inSrc('data/stream.ts', 'data/load.ts', 'data/beacon.ts', 'Words.tsx', 'Other.tsx'),
  )
})

void test('AC-10: the dependency script flags ranges and unlisted packages in every field', () => {
  assertJudged(
    DEPENDENCY,
    inView(
      'caret',
      'tilde',
      'latest',
      'unlisted',
      'peer-caret',
      'peer-unlisted',
      'optional-tilde',
      'optional-unlisted',
      'dev-tailwind',
      'dev-lucide',
      'dev-mui',
      'dev-vite-caret',
      'dev-playwright-test',
      'runtime-axe',
    ),
    [
      ...inView('today', 'exact', 'none', 'dev-tools', 'view-dev-tools'),
      'other/packages/baori/package.json',
    ],
  )
})

void test('AC-12: the motion script flags literal timing including 0s, not tokens or none', () => {
  assertJudged(
    MOTION,
    inSrc(
      'slow.css',
      'spin.css',
      'long-duration.css',
      'anim-duration.css',
      'delay.css',
      'zero.css',
      'zero-long.css',
      'ease.css',
      'mixed.css',
      'Pulse.tsx',
      'Short.tsx',
      'local-var.css',
      'local-only.css',
      'unknown-token.css',
      'color-token.css',
      'fallback.css',
      'webkit.css',
      'shadow.css',
      'tokens.css',
      'Assigned.ts',
      'AssignedKey.ts',
      'AssignedNumber.ts',
      'AssignedVariable.ts',
      'SetProperty.ts',
      'SetLocal.ts',
      'Numeric.tsx',
      'QuotedLong.tsx',
      'QuotedShort.tsx',
      'QuotedLocal.tsx',
      'WebkitKey.tsx',
      'UnknownKey.tsx',
    ),
    inSrc(
      'tokens.css',
      'fade.css',
      'still.css',
      'Named.tsx',
      'prefixed.css',
      'chained.css',
      'local-safe.css',
      'Assigned.ts',
      'Quoted.tsx',
      'Typed.tsx',
    ),
  )
})

void test('AC-10: the build tools the view needs pass, a UI package in devDependencies does not', () => {
  const [found] = fixtureCases(DEPENDENCY, 'fail').get('dev-mui/packages/view/package.json') ?? []
  assert.match(found?.message ?? '', /'@mui\/material' in devDependencies/)
  assert.match(found?.message ?? '', /needs a ruling/)
  const manifest = JSON.parse(read('packages/view/package.json')) as {
    devDependencies: Record<string, string>
  }
  assert.equal('esbuild' in manifest.devDependencies, false)
  for (const name of ['vite', 'playwright', 'axe-core', 'typescript']) {
    assert.ok(name in manifest.devDependencies, name)
  }
})

void test('RL-2d58: the import script flags a UI package however it is imported', () => {
  assertJudged(
    IMPORTS,
    inSrc(
      'Tailwind.css',
      'TailwindUrl.css',
      'Lucide.tsx',
      'Mui.tsx',
      'Dynamic.ts',
      'Required.ts',
      'ReExport.ts',
      'SideEffect.ts',
    ),
    [...inSrc('Allowed.tsx', 'Words.tsx', 'local.css', 'tokens.css'), 'other/src/Outside.tsx'],
  )
})

void test('FR-42: a dependency finding names the allowlist and the ruling', () => {
  const [found] = fixtureCases(DEPENDENCY, 'fail').get('unlisted/packages/view/package.json') ?? []
  assert.match(found?.message ?? '', /allowlist of react, react-dom, @dagrejs\/dagre/)
  assert.match(found?.message ?? '', /needs a ruling/)
})

void test('FR-40: each fail fixture sits at a path shaped like the view', () => {
  for (const script of SCRIPTS) {
    for (const file of fixtureCases(script, 'fail').keys()) {
      assert.match(file, /(^|\/)packages\/view\//, file)
    }
  }
})

const viewFiles = (): string[] =>
  execFileSync('git', ['ls-files', 'packages/view'], { cwd: root, encoding: 'utf8' })
    .trim()
    .split('\n')
    .filter((file) => !file.endsWith('.woff2'))

void test('FR-38: FR-39: the scripts pass on the view this change leaves', () => {
  for (const script of SCRIPTS) assert.deepEqual(findingsOf(script, root, viewFiles()), [], script)
})

void test('NFR-1: the view installs exactly the allowed packages and the lists agree', () => {
  const manifest = JSON.parse(read('packages/view/package.json')) as {
    dependencies: Record<string, string>
  }
  assert.deepEqual(Object.keys(manifest.dependencies), [
    '@baori/contract',
    '@baori/tokens',
    '@dagrejs/dagre',
    'react',
    'react-dom',
  ])
  const allowed = /const ALLOWED = \[([^\]]*)\]/.exec(read(`${base}${DEPENDENCY}.mjs`))?.[1] ?? ''
  const rule = read('docs/instructions/rules/react/dependencies.md')
  for (const [, name = ''] of allowed.matchAll(/'([^']+)'/g)) assert.ok(rule.includes(name), name)
})

const RULE_FILES = ['components', 'state', 'styling', 'motion', 'accessibility', 'dependencies']
const ruleText = (name: string): string => read(`docs/instructions/rules/react/${name}.md`)
const bulletsOf = (text: string): string[] =>
  text.split('\n').filter((line) => line.includes('<!-- @rule RL-'))
const STATED = /Enforced by `[^`]+`|No script( here)? checks this|Not yet running:/

const unstated = (text: string): string[] => bulletsOf(text).filter((line) => !STATED.test(line))

void test('AC-15: every React rule names where it is enforced, or says nothing runs it', () => {
  for (const name of RULE_FILES) {
    assert.ok(bulletsOf(ruleText(name)).length > 0, name)
    assert.deepEqual(unstated(ruleText(name)), [], name)
  }
})

void test('AC-15: a rule that names no enforcement location is reported', () => {
  const planted = `${ruleText('motion')}- Move gently. <!-- @rule RL-0000 -->\n`
  assert.deepEqual(unstated(planted), ['- Move gently. <!-- @rule RL-0000 -->'])
})

void test('AC-15: every script a rule names exists', () => {
  for (const name of RULE_FILES) {
    for (const [, path = ''] of ruleText(name).matchAll(/Enforced by `([^`]+)`/g)) {
      assert.ok(existsSync(join(root, path)), path)
    }
  }
})

void test('AC-15: a rule that says Enforced by has that script in the map under its own id', () => {
  const map = parse(read('docs/instructions/rules/rule-script-map.yml')) as {
    rules: { id: string; scripts: { path: string }[] }[]
  }
  for (const name of RULE_FILES) {
    for (const line of bulletsOf(ruleText(name))) {
      const path = /Enforced by `([^`]+)`/.exec(line)?.[1]
      if (path === undefined) continue
      const id = /@rule (RL-[0-9a-f]+)/.exec(line)?.[1]
      const scripts = map.rules.find((rule) => rule.id === id)?.scripts ?? []
      assert.ok(
        scripts.some((script) => script.path === path),
        `${String(id)} says ${path}`,
      )
    }
  }
})

void test('AC-15: the axe and bundle tests are named, and transform-and-opacity reads as review', () => {
  assert.match(ruleText('accessibility'), /axe checks:[^\n]*test\/walk\.test\.ts/)
  assert.match(ruleText('dependencies'), /300KB gzipped[^\n]*test\/bundle-size\.test\.ts/)
  assert.match(ruleText('motion'), /`opacity` only\. No script checks this/)
})

void test('FR-33: every React rule is in the map, axe has only its runOnly tag script and bundle size none', () => {
  const map = parse(read('docs/instructions/rules/rule-script-map.yml')) as {
    rules: { id: string; text: string; scripts: unknown[] }[]
  }
  for (const name of RULE_FILES) {
    for (const [, id = ''] of ruleText(name).matchAll(/@rule (RL-[0-9a-f]+)/g)) {
      assert.ok(
        map.rules.some((rule) => rule.id === id),
        id,
      )
    }
  }
  const axe = map.rules.filter((rule) => rule.text.includes('axe checks'))
  const bundle = map.rules.filter((rule) => rule.text.includes('300KB gzipped'))
  assert.equal(axe.length, 1)
  assert.equal(bundle.length, 1)
  assert.deepEqual(
    axe[0]?.scripts.map((script) => (script as { path: string }).path),
    ['.paqad/scripts/rules/react/accessibility/001-axe-runonly-tags.mjs'],
  )
  assert.deepEqual(bundle[0]?.scripts, [])
})
