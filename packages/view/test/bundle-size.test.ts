import assert from 'node:assert/strict'
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  utimesSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  BUDGET_BYTES,
  gzippedSize,
  packageRoot,
  requireFreshBundle,
  withinBudget,
} from './bundle-support.js'

const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-bundle-'))

void test('AC-11 AC-30 AC-83: the built JS and CSS stay under 300KB gzipped with the two Jakarta fonts counted apart', () => {
  const assets = requireFreshBundle()
  const size = gzippedSize(assets)
  assert.ok(size > 0)
  assert.ok(withinBudget(size), `the bundle is ${String(size)} bytes gzipped`)
  const fonts = readdirSync(assets).filter((name) => /\.(woff2?|ttf|otf)$/.test(name))
  assert.deepEqual(fonts.map((name) => name.replace(/-[\w-]{8}\.ttf$/, '.ttf')).sort(), [
    'jakarta-body.ttf',
    'jakarta-semibold.ttf',
  ])
  const css = readdirSync(assets)
    .filter((name) => name.endsWith('.css'))
    .map((name) => readFileSync(join(assets, name), 'utf8'))
    .join('')
  assert.doesNotMatch(css, /Space Grotesk|font-family:\s*['"]?Inter|JetBrains Mono/)
  assert.equal(css.split('@font-face').length - 1, 2)
})

void test('AC-11: a bundle of exactly 300KB fails, one byte less passes, and zero bytes fails', () => {
  assert.equal(withinBudget(BUDGET_BYTES), false)
  assert.equal(withinBudget(BUDGET_BYTES - 1), true)
  assert.equal(withinBudget(0), false)
})

void test('AC-11: a missing bundle fails with a sentence naming the build', () => {
  const root = scratch()
  try {
    assert.throws(() => requireFreshBundle(root), /Run npm run build first/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('AC-11: an empty or older bundle fails with a sentence naming the build', () => {
  const root = scratch()
  try {
    mkdirSync(join(root, 'static', 'assets'), { recursive: true })
    mkdirSync(join(root, 'src'))
    writeFileSync(join(root, 'static', 'index.html'), 'x')
    assert.throws(() => requireFreshBundle(root), /holds no code/)
    writeFileSync(join(root, 'static', 'assets', 'a.js'), 'x')
    const later = new Date(Date.now() + 60_000)
    writeFileSync(join(root, 'src', 'a.ts'), 'x')

    utimesSync(join(root, 'src', 'a.ts'), later, later)
    assert.throws(() => requireFreshBundle(root), /older than src/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

const sourceFiles = (): string[] =>
  readdirSync(join(packageRoot, 'src'), { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile() && /\.tsx?$/.test(entry.name))
    .map((entry) => join(entry.parentPath, entry.name))

const VALUE_IMPORT = /^import\s+(?!type\b)[^'"]*from\s+'([^.'][^']*)'/gm

void test('AC-11: the view imports only react, react-dom and @dagrejs/dagre as third parties', () => {
  const names = new Set<string>()
  for (const file of sourceFiles()) {
    for (const [, name = ''] of readFileSync(file, 'utf8').matchAll(VALUE_IMPORT)) names.add(name)
  }
  for (const name of names) {
    assert.match(name, /^(react|react\/.*|react-dom\/.*|react-dom|@dagrejs\/dagre|@baori\/.*)$/)
  }
})

void test('AC-36: no ajv reaches the bundle', () => {
  const assets = requireFreshBundle()
  for (const name of readdirSync(assets).filter((file) => file.endsWith('.js'))) {
    assert.doesNotMatch(readFileSync(join(assets, name), 'utf8'), /strictTypes|ajv-formats|Ajv/)
  }
})

const FRAME_FILES = [
  'src/state/story/frame/frames.ts',
  'src/state/story/frame/frame-captions.ts',
  'src/components/story/TitleCard.tsx',
  'src/components/story/CreditsCard.tsx',
  'src/components/story/FrameList.tsx',
  'src/components/story/StageFrame.tsx',
] as const

const codeLines = (file: string): number =>
  readFileSync(join(packageRoot, file), 'utf8')
    .split('\n')
    .filter((line) => line.trim() !== '' && !/^\s*(\/\/|\/\*\*?|\*)/.test(line)).length

void test('AC-39: with the title and credits cards the bundle stays under 300KB and every frame file in its limits', () => {
  const size = gzippedSize(requireFreshBundle())
  assert.ok(size < BUDGET_BYTES, `the bundle is ${String(size)} bytes gzipped`)
  for (const file of FRAME_FILES) assert.ok(codeLines(file) <= 150, file)
  for (const folder of ['src/state/story/frame', 'src/components/story', 'src/state/story']) {
    const sources = readdirSync(join(packageRoot, folder)).filter((name) => /\.tsx?$/.test(name))
    assert.ok(sources.length <= 12, `${folder} holds ${String(sources.length)} files`)
  }
})

void test('AC-22: the view build leaves the Vite target at its default', () => {
  const manifest = JSON.parse(readFileSync(join(packageRoot, 'package.json'), 'utf8')) as {
    scripts: Record<string, string>
  }
  assert.doesNotMatch(manifest.scripts.build ?? '', /--target\b/)
  assert.match(manifest.scripts.build ?? '', /vite build src --outDir \.\.\/static --emptyOutDir/)
})
