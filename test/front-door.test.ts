// Keeps the repository's front door true (issue 155 part B): the readme, the contributor guide, the security policy,
// the changelog, the code owners, the issue forms and the pull request template. It reads files only.
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import * as prettier from 'prettier'
import { parse } from 'yaml'

import { approvalsOf, read, root, section, shipped } from './tooling/front-door.js'

const README = 'README.md'
const CONTRIBUTING = 'CONTRIBUTING.md'
const SECURITY = 'SECURITY.md'
const CHANGELOG = 'CHANGELOG.md'
const PR_TEMPLATE = '.github/pull_request_template.md'
const BUG_FORM = '.github/ISSUE_TEMPLATE/bug_report.yml'
const FEATURE_FORM = '.github/ISSUE_TEMPLATE/feature_request.yml'
const FORMS_CONFIG = '.github/ISSUE_TEMPLATE/config.yml'
const PRIVATE_REPORTING = 'https://github.com/baori-ai/baori/security/advisories/new'
const DISCUSSIONS = 'https://github.com/baori-ai/baori/discussions'
const RELEASES = 'https://github.com/baori-ai/baori/releases'
const TRACING_GUIDE = 'docs/instructions/telemetry/README.md'
const MAINTAINER = '@HLasani'
const EMAIL = /[\w.+-]+@[\w-]+(?:\.[\w-]+)+/u

/** The text of each level-two heading, in order. */
const headings = (text: string): string[] =>
  [...text.matchAll(/^## (.+)$/gmu)].map((match) => (match[1] ?? '').trim())

/** The targets of the Markdown links in the text. */
const links = (text: string): string[] =>
  [...text.matchAll(/\]\(([^)\s]+)\)/gu)].map((match) => match[1] ?? '')

void test('AC-1: the readme says what is released and no longer that nothing is', () => {
  const readme = read(README)
  assert.doesNotMatch(readme, /Nothing here is released yet/u)
  const status = section(readme, 'Status')
  assert.match(status, /0\.1\.1 is on npm/u)
  assert.match(status, /0\.2\.0, the next release, is the first with a public install that works/u)
  assert.match(status, /`npm view baori version`/u)
})

void test('AC-2: the readme leads from what is released to the install, the examples and the tracing guide', () => {
  const readme = read(README)
  const order = headings(readme)
  const at = ['Status', 'Install', 'The examples', 'Traces in five minutes'].map((one) =>
    order.indexOf(one),
  )
  assert.ok(
    at.every((one, index) => one >= 0 && one === index),
    `the first sections are ${order.slice(0, 4).join(', ')}`,
  )
  const firstExample = readme.indexOf('](examples/')
  const tracing = readme.indexOf(`](${TRACING_GUIDE})`)
  assert.ok(readme.indexOf('\n## Install\n') < firstExample, 'an example comes before the install')
  assert.ok(firstExample < tracing, 'the tracing guide comes before the examples')
})

void test('AC-3: the readme lists every shipped example once, with its readme and its command, and no other', async () => {
  const readme = read(README)
  const examples = section(readme, 'The examples')
  for (const name of await shipped()) {
    assert.ok(existsSync(join(root, 'examples', name, 'README.md')), `${name} has no README.md`)
    assert.equal(
      examples.split(`](examples/${name}/README.md)`).length - 1,
      1,
      `${name} is not linked once`,
    )
    assert.ok(
      examples.includes(`\`npm create baori my-app -- --example ${name}\``),
      `${name} has no command`,
    )
  }
  assert.doesNotMatch(readme, /pilot-brain/u)
  assert.ok(readme.includes(`](${TRACING_GUIDE})`), 'the readme does not link the tracing guide')
})

void test('AC-4: every relative link of the front door resolves to a file', () => {
  for (const file of [README, CONTRIBUTING, SECURITY, CHANGELOG, PR_TEMPLATE]) {
    for (const link of links(read(file))) {
      if (/^[a-z]+:/u.test(link) || link.startsWith('#')) continue
      const path = decodeURI(link.split('#')[0] ?? '')
      assert.ok(
        existsSync(join(root, dirname(file), path)),
        `${file} links ${link}, which is missing`,
      )
    }
  }
  const readme = read(README)
  for (const linked of [CONTRIBUTING, SECURITY, CHANGELOG])
    assert.ok(links(readme).includes(linked), `the readme does not link ${linked}`)
})

void test('AC-5: the readme keeps the clone route for a version before 0.2.0', () => {
  const readme = read(README)
  assert.match(readme, /^#{2,3} Try it from a clone$/mu)
  assert.ok(section(readme, 'Install').includes('(#try-it-from-a-clone)'))
})

void test('AC-6: the security policy gives one private route, a 72-hour acknowledgement and no address', () => {
  const policy = read(SECURITY)
  assert.deepEqual(
    links(policy).filter((link) => /^[a-z]+:/u.test(link)),
    [PRIVATE_REPORTING],
    'the one route is not private vulnerability reporting',
  )
  assert.match(policy, /72 hours/u)
  assert.match(policy, /Never put a vulnerability in a public issue/u)
  for (const file of [SECURITY, BUG_FORM, FEATURE_FORM, FORMS_CONFIG])
    assert.doesNotMatch(read(file), EMAIL, `${file} holds an email address`)
})

void test('AC-7: the contributor guide names only scripts and tooling the repository has', () => {
  const guide = read(CONTRIBUTING)
  const { scripts } = JSON.parse(read('package.json')) as { scripts: Record<string, string> }
  const named = [...guide.matchAll(/npm run ([\w:-]+)/gu)].map((match) => match[1] ?? '')
  assert.ok(named.includes('dev') && named.includes('build'), 'npm run build or dev is missing')
  for (const name of named) assert.ok(name in scripts, `npm run ${name} is not a script`)
  const files = [...guide.matchAll(/node (scripts\/[\w./-]+)/gu)].map((match) => match[1] ?? '')
  assert.ok(files.includes('scripts/checks.mjs'), 'the gate is not named')
  for (const file of files) assert.ok(existsSync(join(root, file)), `${file} is missing`)
  const lefthook = parse(read('lefthook.yml')) as {
    'pre-push': { jobs: { name: string; run: string }[] }
  }
  const checks = lefthook['pre-push'].jobs.find((job) => job.name === 'checks')
  assert.equal(checks?.run, 'node scripts/checks.mjs')
  assert.doesNotMatch(guide, /changeset/iu)
})

void test('AC-8: the contributor guide asks for the DCO sign-off, gives the fix and claims no check', () => {
  const guide = read(CONTRIBUTING)
  assert.ok(guide.includes('`git commit -s`'))
  assert.ok(guide.includes('git commit --amend -s') || guide.includes('git rebase --signoff'))
  assert.match(guide, /No check enforces the sign-off yet/u)
})

void test('AC-9: every tracked path has a code owner, and the maintainers own the sensitive paths', () => {
  const rules = read('.github/CODEOWNERS')
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '' && !line.startsWith('#'))
    .map((line) => line.split(/\s+/u))
  assert.deepEqual(rules[0], ['*', MAINTAINER], 'the first rule is not the catch-all')
  const patterns = rules.map(([pattern]) => pattern ?? '')
  for (const path of ['/packages/contract/', '/runtime/', '/.github/', '/SECURITY.md'])
    assert.ok(patterns.includes(path), `no rule for ${path}`)
  for (const [pattern, ...owners] of rules)
    assert.ok(owners.includes(MAINTAINER), `${pattern ?? ''} does not name ${MAINTAINER}`)
  const matches = (pattern: string, file: string): boolean => {
    if (pattern === '*') return true
    assert.ok(pattern.startsWith('/'), `${pattern}: only * and paths from the root are used`)
    return pattern.endsWith('/') ? `/${file}`.startsWith(pattern) : `/${file}` === pattern
  }
  const files = execFileSync('git', ['ls-files', '-z'], { cwd: root, encoding: 'utf8' })
    .split('\0')
    .filter((file) => file !== '')
  const orphans = files.filter((file) => !patterns.some((pattern) => matches(pattern, file)))
  assert.deepEqual(orphans, [], 'these files have no code owner')
})

interface FormItem {
  readonly type?: string
  readonly id?: string
  readonly attributes?: { label?: string; description?: string; value?: string }
  readonly validations?: { required?: boolean }
}

interface Form {
  readonly name?: unknown
  readonly description?: unknown
  readonly body?: FormItem[]
}

const FORM_TYPES = new Set(['markdown', 'textarea', 'input', 'dropdown', 'checkboxes'])

void test('AC-10: the bug and feature forms parse as GitHub issue forms', () => {
  const forms = Object.fromEntries(
    [BUG_FORM, FEATURE_FORM].map((file) => {
      let form: Form
      try {
        form = parse(read(file)) as Form
      } catch (error) {
        assert.fail(`${file} is not YAML: ${String(error)}`)
      }
      assert.equal(typeof form.name, 'string', `${file} has no name`)
      assert.equal(typeof form.description, 'string', `${file} has no description`)
      const body = form.body ?? []
      assert.ok(body.length > 0, `${file} has no body`)
      const ids = body.flatMap((item) => (item.id === undefined ? [] : [item.id]))
      assert.equal(new Set(ids).size, ids.length, `${file} repeats an id`)
      for (const item of body)
        assert.ok(
          FORM_TYPES.has(item.type ?? ''),
          `${file} has a body item of type ${item.type ?? 'none'}`,
        )
      return [file, body]
    }),
  ) as Record<string, FormItem[]>
  const sentence = (forms[FEATURE_FORM] ?? []).find(
    (item) => item.attributes?.label === 'The sentence the API would read',
  )
  assert.equal(sentence?.type, 'textarea', `${FEATURE_FORM} does not ask for the API sentence`)
  assert.equal(sentence.validations?.required, true, 'the API sentence is not required')
  const bug = JSON.stringify(forms[BUG_FORM])
  assert.match(bug, /Remove secrets, tokens and customer data from logs and traces/u)
  assert.match(bug, /SECURITY\.md/u)
})

void test('AC-11: the issue chooser keeps blank issues and links private reporting and the Discussions', () => {
  const config = parse(read(FORMS_CONFIG)) as {
    blank_issues_enabled?: boolean
    contact_links?: { name: string; url: string }[]
  }
  assert.equal(config.blank_issues_enabled, true)
  assert.deepEqual(
    (config.contact_links ?? []).map((link) => [link.name, link.url]),
    [
      ['Report a vulnerability', PRIVATE_REPORTING],
      ['Ask a question', DISCUSSIONS],
    ],
  )
})

void test('AC-12: the pull request template asks What, Why, How verified, Risk and rollback', () => {
  const template = read(PR_TEMPLATE)
  assert.deepEqual(headings(template), ['What', 'Why', 'How verified', 'Risk and rollback'])
  assert.match(template, /^Closes #$/mu)
})

void test('AC-13: the changelog holds 0.2.0, then 0.1.1 of 17 December 2026, and points to the releases', () => {
  const changelog = read(CHANGELOG)
  const next = changelog.search(/^## 0\.2\.0\b/mu)
  const first = changelog.search(/^## 0\.1\.1, 17 December 2026$/mu)
  assert.ok(next >= 0 && first > next, 'the 0.2.0 section does not come before the 0.1.1 one')
  assert.ok(
    links(changelog).some((link) => link === RELEASES),
    'no link to the releases',
  )
})

void test('AC-18: every front-door file is formatted as prettier formats it', async () => {
  const files = [
    README,
    CONTRIBUTING,
    SECURITY,
    CHANGELOG,
    PR_TEMPLATE,
    BUG_FORM,
    FEATURE_FORM,
    FORMS_CONFIG,
    '.github/workflows/release-notes.yml',
  ]
  for (const file of files) {
    const filepath = join(root, file)
    const options = (await prettier.resolveConfig(filepath)) ?? {}
    assert.ok(
      await prettier.check(read(file), { ...options, filepath }),
      `${file} is not formatted`,
    )
  }
})

// @obligation AC-4
void test('AC-4: no shipped example readme holds the repository-only build line, and each says how to get the guard', async () => {
  for (const example of await shipped()) {
    const text = read(`examples/${example}/README.md`)
    assert.doesNotMatch(text, /`npm run build` at the repository root builds/u, example)
    assert.match(section(text, 'Install'), /The guard comes ready with `npm install`/u, example)
  }
})

// @obligation AC-4
void test('AC-4: each approver an example readme names can answer the approval it is shown for', async () => {
  const named: string[] = []
  for (const example of await shipped()) {
    const text = read(`examples/${example}/README.md`)
    const approvals = approvalsOf(example)
    for (const [, person = '', key = ''] of text.matchAll(/`(\w+)` can answer `(\w+)`/gu)) {
      const people = read(`examples/${example}/agents/config/approvers.ts`)
      const roles = new RegExp(`${person}: \\{ roles: \\[([^\\]]*)\\]`, 'u').exec(people)?.[1] ?? ''
      const slots = approvals.get(key)?.approvers ?? []
      assert.ok(
        slots.some((slot) => roles.includes(`'${slot}'`)),
        `${example}: ${person} cannot answer ${key}`,
      )
      named.push(`${person} ${key}`)
    }
    assert.doesNotMatch(text, /in this demo/u, example)
  }
  assert.deepEqual(named, ['sara largeRefund', 'sara fourEyes', 'maya fourEyes'])
})

// @obligation AC-32
void test('AC-32: the Acme Shop readme and its module page say what the loop does, how to run it at scale and what may read skipped', () => {
  for (const [file, heading] of [
    ['examples/acme-shop/README.md', 'A loop over the orders'],
    ['docs/modules/acme-shop/index/summary.md', 'Its loop'],
  ] as const) {
    const text = section(read(file), heading)
    assert.match(text, /lists the five orders/u, file)
    assert.match(text, /`\.each` runs .*`CheckReturned`/u, file)
    assert.match(text, /counts the orders that came back/u, file)
    assert.match(text, /npx baori test --scale/u, file)
    assert.match(text, /in the middle of a batch.* may read `skipped`.* with five items/u, file)
  }
})

// @obligation AC-33
void test('AC-33: the same five examples ship, and the loop agent that left the lead follow-up is named only in the log of decisions', async () => {
  assert.deepEqual([...(await shipped())].sort(), [
    'acme-shop',
    'ask-the-handbook',
    'lead-follow-up',
    'meeting-follow-up',
    'support-triage',
  ])
  const gone = 'lead-?list|sort-?lead|tidy-?list|sorted-?leads|listed-?lead'
  const records = [':!docs/decisions-during-build.md', ':!.paqad', ':!test/front-door.test.ts']
  const named = spawnSync('git', ['grep', '-liE', gone, '--', '.', ...records], {
    cwd: root,
    encoding: 'utf8',
  })
  assert.equal(named.stdout, '')
})
