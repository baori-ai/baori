import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'

const root = fileURLToPath(new URL('..', import.meta.url))
const base = '.paqad/scripts/rules/react/'
const read = (path: string): string => readFileSync(join(root, path), 'utf8')
const src = 'packages/view/src/'

interface Finding {
  readonly file: string
  readonly line?: number
  readonly message: string
}

const findingsOf = (script: string, projectRoot: string, files: string[]): Finding[] => {
  const input = JSON.stringify({ projectRoot, files })
  const output = execFileSync('node', [join(root, base, `${script}.mjs`)], {
    input,
    encoding: 'utf8',
  })
  return (JSON.parse(output) as { findings: Finding[] }).findings
}

const filesIn = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(folder, join(entry.parentPath, entry.name)))
    .sort()

/** Each fixture file on its own, so one case can never hide behind another. */
const fixtureCases = (script: string, side: string): Map<string, Finding[]> => {
  const folder = join(root, base, script, '__fixtures__', side)
  return new Map(filesIn(folder).map((file) => [file, findingsOf(script, folder, [file])]))
}

const assertJudged = (script: string, flagged: string[], clean: string[]): void => {
  const fail = fixtureCases(script, 'fail')
  const pass = fixtureCases(script, 'pass')
  assert.deepEqual([...fail.keys()], [...flagged].sort())
  assert.deepEqual([...pass.keys()], [...clean].sort())
  for (const [file, found] of fail) assert.ok(found.length > 0, `${file} was not flagged`)
  for (const [file, found] of pass) assert.deepEqual(found, [], `${file} was flagged`)
}

const COLOR = 'styling/001-no-color-literals'
const STYLE = 'styling/002-style-prop-allowlist'
const COMPONENT = 'components/001-one-component-per-file'
const NETWORK = 'state/001-network-only-in-data'
const DEPENDENCY = 'dependencies/001-allowlist-and-pins'
const MOTION = 'motion/001-motion-values-from-tokens'
const IMPORTS = 'styling/003-imports-allowed'
const SCRIPTS = [COLOR, STYLE, COMPONENT, NETWORK, DEPENDENCY, MOTION, IMPORTS]

const inSrc = (...names: string[]): string[] => names.map((name) => `${src}${name}`)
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

void test('AC-7: the color script flags every literal form, and not tokens or anchors', () => {
  assertJudged(
    COLOR,
    inSrc(
      'Hex3.tsx',
      'Hex4.tsx',
      'Hex6.tsx',
      'Hex8.tsx',
      'HexUpper.tsx',
      'hex.css',
      'rgb.css',
      'rgba.css',
      'hsl.css',
      'hsla.ts',
    ),
    inSrc('tokens.css', 'Box.tsx', 'Anchor.tsx', 'selector.css', 'Clip.tsx'),
  )
})

void test('AC-8: the style script passes transform alone and nothing else', () => {
  assertJudged(
    STYLE,
    inSrc('Painted.tsx', 'Beside.tsx', 'Variable.tsx', 'Spread.tsx', 'Computed.tsx'),
    inSrc('Moved.tsx', 'Short.tsx', 'None.tsx'),
  )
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
    ),
    [...inView('today', 'exact', 'none', 'dev-tools'), 'other/packages/baori/package.json'],
  )
})

void test('AC-11: the component script flags two components and a wrong file name', () => {
  assertJudged(
    COMPONENT,
    inSrc('Two.tsx', 'Misnamed.tsx', 'TwoMemo.tsx'),
    inSrc('Step.tsx', 'Helper.tsx', 'Memo.tsx', 'Wrapped.tsx', 'Step.test.tsx', 'plain.tsx'),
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
  assert.deepEqual(Object.keys(manifest.devDependencies), ['esbuild'])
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

void test('NFR-1: the view installs none of the allowed packages and the lists agree', () => {
  const manifest = JSON.parse(read('packages/view/package.json')) as {
    dependencies: Record<string, string>
  }
  assert.deepEqual(Object.keys(manifest.dependencies), ['@baori/contract'])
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

void test('AC-15: axe, bundle size and transform-and-opacity read as not running', () => {
  assert.match(ruleText('accessibility'), /axe checks\. Not yet running:/)
  assert.match(ruleText('dependencies'), /300KB gzipped[^\n]*Not yet running:/)
  assert.match(ruleText('motion'), /`opacity` only\. No script checks this/)
})

void test('FR-33: every React rule is in the map, and axe and bundle size have no script', () => {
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
  const later = map.rules.filter((rule) => /axe checks|300KB gzipped/.test(rule.text))
  assert.equal(later.length, 2)
  for (const rule of later) {
    assert.deepEqual(rule.scripts, [])
    assert.match(rule.text, /Not yet running/)
  }
})
