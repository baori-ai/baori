/** The app guard on searches that also read files git ignores (issue 195). */
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

import { ignoreGlob, takesIn } from '../src/cli/hook/guard/ignore-glob.js'
import { called, ran, refusalOf, savedCase, withCase } from './app-guard/app-guard-support.js'
import { existingRepo, type Repo, withRepo } from './create/repo-kinds.js'

const said = (repo: Repo, safe: string): string =>
  `Nothing was read or changed. This search also reads files that git ignores, and ${repo.app} holds saved cases. Search in this form, which skips them: ${safe}`

const listed = 'git ls-files -co --exclude-standard'

/** Each form of a search that reads ignored files, started at the top, and the same search without them. */
const forms: readonly (readonly [string, string])[] = [
  ['grep -r needle', 'git grep --untracked needle'],
  ['grep -rn needle .', 'git grep --untracked -n needle'],
  [
    'grep -Rin "a needle" . --include="*.yaml"',
    "git grep --untracked -i -n 'a needle' -- '*.yaml'",
  ],
  ['egrep --recursive -e needle . 2>/dev/null', 'git grep --untracked -e needle'],
  ['grep -d recurse needle .', 'git grep --untracked needle'],
  ['grep -r needle . | head', 'git grep --untracked needle'],
  ['sudo env A=1 grep -r needle', 'git grep --untracked needle'],
  ['bash -c "grep -r needle ."', 'git grep --untracked needle'],
  ['echo $(grep -rl needle .)', 'git grep --untracked -l needle'],
  ['rg --no-ignore needle', 'rg needle'],
  ['rg -uu needle', 'rg needle'],
  ['rg -nuu needle', 'rg -n needle'],
  ['rg --no-ignore-vcs --hidden needle .', 'rg --hidden needle .'],
  ["rg -g '*' needle", 'rg needle'],
  ["rg --glob='**/*' -i needle", 'rg -i needle'],
  ['git grep --no-index needle', 'git grep --untracked needle'],
  ['git grep --untracked --no-exclude-standard needle', 'git grep --untracked needle'],
  ['ack needle', 'git grep --untracked needle'],
  ['ag -U needle', 'git grep --untracked needle'],
  ['find . -type f -exec grep needle {} +', listed],
  ["find . -name '*.yaml' | xargs cat", `${listed} -- '*.yaml'`],
  ['cat $(find . -type f)', listed],
  ['fd -I . -x cat', listed],
]

/** Searches and commands of the same repository that read no ignored file below agents/. */
const passing = [
  'rg needle',
  'rg --hidden -n needle .',
  "rg -g '*.ts' needle",
  "rg -g '!agents/**' needle",
  'git grep needle',
  'git grep --untracked needle',
  'git status',
  'git push origin main',
  'grep needle src/shop.ts',
  'grep -r needle src',
  'grep -rn agents src',
  'cd src && grep -r needle . | head 2>&1',
  'rg -uu needle src',
  'grep -r needle . --exclude-dir=.baori',
  "find . -name '*.ts' -exec grep needle {} +",
  'find . -type f',
  'find src -type f | xargs cat',
  'fd shop',
  'ag needle',
]

void test('AC-86: with a saved case, a search that reads ignored files at or above agents/ is refused with the same search without them', () =>
  withRepo(existingRepo, (repo) => {
    withCase(repo)
    for (const [command, safe] of forms)
      assert.equal(ran(command, repo.top), said(repo, safe), command)
    const src = join(repo.top, 'src')
    assert.equal(ran('grep -r needle ..', src), said(repo, 'git grep --untracked needle -- ..'))
    assert.equal(
      ran('cd src && grep -r needle ..', repo.top),
      said(repo, 'git grep --untracked needle -- ..'),
    )
    assert.match(ran('(cd src) ; grep -r needle .', repo.top) ?? 'passed', /holds saved cases/u)
  }))

void test('AC-86: plain searches, git and a search in a folder of the team pass, and with no saved case every form passes', () =>
  withRepo(existingRepo, (repo) => {
    const all = forms.map(([command]) => command)
    for (const command of [...all, ...passing])
      assert.equal(ran(command, repo.top), undefined, command)
    withCase(repo)
    for (const command of passing) assert.equal(ran(command, repo.top), undefined, command)
  }))

void test('AC-86: each form that git runs in place of a refused search does not show the saved case', () =>
  withRepo(existingRepo, (repo) => {
    withCase(repo)
    repo.write('src/new.yaml', 'a needle\n')
    for (const [, safe] of forms.filter(([, one]) => one.startsWith('git '))) {
      const out = execFileSync('sh', ['-c', safe], { cwd: repo.top, encoding: 'utf8' })
      assert.ok(out.includes('src/new.yaml'), safe)
      assert.ok(!out.includes(savedCase), safe)
    }
  }))

void test('AC-86: an app below the top that git does not know yet is found, and so is a case a session at the top saved', () =>
  withRepo(
    () => existingRepo('services/billing'),
    async (repo) => {
      withCase(repo)
      assert.equal(ran('grep -r needle .', repo.top), said(repo, 'git grep --untracked needle'))
      repo.commit()
      assert.equal(ran('grep -r needle .', repo.top), said(repo, 'git grep --untracked needle'))
      await withRepo(existingRepo, (other) => {
        other.write(`.baori/cases/${savedCase}.yaml`, 'summary: needle\n')
        assert.equal(ran('grep -r needle .', other.top), said(other, 'git grep --untracked needle'))
        assert.match(ran('cat .baori/cases/*', other.top) ?? 'passed', /Saved cases stay closed/u)
      })
    },
  ))

void test('AC-86: the Grep tool passes, unless its glob brings ignored files back or names the app', () =>
  withRepo(existingRepo, (repo) => {
    withCase(repo)
    const at = { opened: repo.top }
    const grep = (glob?: string) => called('Grep', { pattern: 'needle', glob }, at)
    for (const glob of [undefined, '*.ts', '*.{ts,yaml}', 'src/**', '!agents/**'])
      assert.equal(grep(glob), undefined, glob)
    for (const glob of ['*', '**', '**/*'])
      assert.equal(grep(glob), said(repo, `the same search without the glob ${glob}`))
    for (const glob of ['agents/**', '**/agents/**', '*.ts,agents/*.md'])
      assert.match(grep(glob) ?? 'passed', /Open .*agents in your AI tool/u, glob)
    for (const pattern of ['agents/**/*.ts', '**/.baori/**', '{agents,src}/*'])
      assert.match(called('Glob', { pattern }, at) ?? 'passed', /Open .*agents in your AI tool/u)
    assert.equal(called('Glob', { pattern: '**/*.ts' }, at), undefined)
  }))

void test('AC-147: a search tool that a dated try shows to read ignored files is refused while a saved case exists', () =>
  withRepo(existingRepo, (repo) => {
    const settings = { cwd: repo.top, projectDir: repo.top, readingIgnored: ['Glob', 'Grep'] }
    const call = (tool: string, input: Record<string, unknown>) =>
      refusalOf(JSON.stringify({ cwd: repo.top, tool_name: tool, tool_input: input }), settings)
    assert.equal(call('Glob', { pattern: '**/*.ts' }), undefined)
    withCase(repo)
    assert.equal(call('Glob', { pattern: '**/*.ts' }), said(repo, listed))
    assert.equal(call('Grep', { pattern: 'a b' }), said(repo, "git grep --untracked -e 'a b'"))
    assert.equal(call('Grep', { pattern: 'a', path: 'src' }), undefined)
  }))

/** The globs were tried with ripgrep 14.1.1 on 1 January 2027 on a case that .gitignore leaves out. */
void test('AC-86: a glob is read as ripgrep reads it, and one that cannot be read counts as taking every file', () => {
  const file = `agents/.baori/cases/${savedCase}.yaml`
  for (const glob of ['*', '**', '**/*', '*/**', '**/.baori/**', 'agents/**', '{src,agents}/**'])
    assert.ok(takesIn(glob, file), glob)
  for (const glob of ['', '!x', '*.yaml', '*.ts', 'src/**', 'd*', 'cases', '**/cases/**', '*/'])
    assert.ok(!takesIn(glob, file), glob)
  assert.ok(ignoreGlob('[a-z]?.[!x]s').test('ab.ts'))
  assert.ok(!ignoreGlob('[a-z]?.[!x]s').test('ab.xs'))
  assert.ok(takesIn('[z-a]', file))
})
