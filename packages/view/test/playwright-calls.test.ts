import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const repo = join(import.meta.dirname, '..', '..', '..')

/** Every tracked script in the repo that drives a browser through Playwright, rule fixtures aside. */
const playwrightFiles = (): readonly string[] =>
  execFileSync('git', ['ls-files', '*.ts', '*.tsx', '*.mts', '*.js', '*.mjs'], {
    cwd: repo,
    encoding: 'utf8',
  })
    .split('\n')
    .filter((file) => file !== '' && !file.includes('__fixtures__/'))
    .filter((file) =>
      /from\s*['"](?:playwright|playwright-core|@playwright\/test)['"]/u.test(
        readFileSync(join(repo, file), 'utf8'),
      ),
    )

/** The recording script keeps its pacing pauses by the owner's ruling D-01M7H6Q4J0YFSE7D31WKN4PT9H. */
const PACED = 'packages/view/scripts/story-media.ts'

const BANNED =
  /\b(?:page|keyboard|\w+Page)\.(?:click|fill|textContent|getAttribute|waitForSelector|\$\$?eval)\(/gu

const hits = (pattern: RegExp, keep: (file: string) => boolean): readonly string[] =>
  playwrightFiles()
    .filter(keep)
    .flatMap((file) =>
      readFileSync(join(repo, file), 'utf8')
        .split('\n')
        .flatMap((line, index) =>
          [...line.matchAll(pattern)].map((match) => `${file}:${String(index + 1)} ${match[0]}`),
        ),
    )

void test('AC-26: the Playwright code acts, waits and reads only through locators', () => {
  assert.ok(playwrightFiles().includes(PACED))
  assert.deepEqual(
    hits(BANNED, () => true),
    [],
  )
})

void test('AC-26: a fixed waitForTimeout pause is left only in the recording script', () => {
  assert.deepEqual(
    hits(/\bwaitForTimeout\(/gu, (file) => file !== PACED),
    [],
  )
})
