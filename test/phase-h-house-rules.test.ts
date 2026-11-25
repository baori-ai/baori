import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const BASE = 'main'

const git = (...args: string[]): string[] =>
  execFileSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 28 })
    .split('\n')
    .filter((line) => line !== '')

const baseRef = (): string => {
  try {
    return git('merge-base', 'HEAD', BASE)[0] ?? BASE
  } catch {
    return 'HEAD'
  }
}

const KEPT_OUT =
  /(^|\/)(node_modules|dist|vendor|\.git|\.baori)\/|^\.(paqad|claude|codex|idea)\/|package-lock\.json$|\.(png|jpe?g|gif|webp|ico|pdf|woff2?|ttf|zip|gz|tgz|map|tsbuildinfo)$|^runtime\/cmd\/guard\/guard$/u

/** The files this change adds: the ones on the branch since main and the ones not yet committed. */
const newFiles = (): string[] =>
  [
    ...git('diff', '--name-only', '--diff-filter=A', baseRef(), '--', '.'),
    ...git('ls-files', '--others', '--exclude-standard'),
  ]
    .filter((file) => !KEPT_OUT.test(file) && existsSync(join(root, file)))
    .sort()

const RETIRED = /\b(chunks?|pieces?|waves?)\b|home database/iu
const SCREEN_ONLY = /\bhibernat\w*/iu
const SCREENS = /^packages\/view\/src\/(components|state)\/(brain|learning)\//u
const WORDS = /^docs\/.*\.md$|^packages\/(momo|brain)\/README\.md$/u
const NOT_WORDS = /^docs\/design\/remaining-build\.md$/u

const rule = (script: string, files: readonly string[]): { file: string; message: string }[] => {
  const ran = spawnSync(process.execPath, [join(root, '.paqad/scripts/rules', script)], {
    input: JSON.stringify({ projectRoot: root, files }),
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  return (JSON.parse(ran.stdout) as { findings: { file: string; message: string }[] }).findings
}

/** @obligation AC-110 */
void test('AC: house rules hold on every new file', () => {
  const files = newFiles()
  assert.equal(new Set(files).size, files.length, 'the new file listing names a file twice')
  const dashes = rule('baori/constitution/001-no-em-dash.mjs', files)
  assert.deepEqual(dashes, [], 'a new file holds an em dash')
  const crowded = rule('baori/code-shape/003-directory-size.mjs', files)
  assert.deepEqual(crowded, [], 'a new folder holds more than 12 source files')
  const retired = files
    .filter((file) => SCREENS.test(file) || (WORDS.test(file) && !NOT_WORDS.test(file)))
    .flatMap((file) =>
      readFileSync(join(root, file), 'utf8')
        .split('\n')
        .map((line, at) => ({ file, line: at + 1, text: line }))
        .filter(({ text }) => RETIRED.test(text) || (SCREENS.test(file) && SCREEN_ONLY.test(text)))
        .map(({ file: where, line, text }) => `${where}:${String(line)}: ${text.trim()}`),
    )
  assert.deepEqual(retired, [], 'a new screen or doc uses a retired word')
})
