import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const change = '01M804BX743JSRJZK9P7MTRT0E'
const remaining = 'docs/design/remaining-build.md'
const emDash = String.fromCharCode(0x2014)

const rowOf = (text: string, key: string): string => {
  const row = text.split('\n').find((line) => line.startsWith(`| ${key} `))
  assert.ok(row !== undefined, `${key} has no row`)
  return row
}

const todayLine = (text: string, heading: string): string => {
  const start = text.indexOf(heading)
  assert.ok(start >= 0, `${heading} is missing`)
  const rest = text.slice(start + heading.length)
  const next = rest.search(/\n#{2,3} /u)
  const section = next < 0 ? rest : rest.slice(0, next)
  const line = section
    .split('\n')
    .find((candidate) => candidate.startsWith(`- **Today (change ${change}):**`))
  assert.ok(line !== undefined, `${heading} has no Today line for ${change}`)
  return line
}

const goTestNames = (): Set<string> => {
  const names = new Set<string>()
  const files = readdirSync(join(root, 'runtime'), { recursive: true, encoding: 'utf8' })
  for (const file of files) {
    if (!file.endsWith('_test.go')) continue
    const text = read(join('runtime', file))
    for (const [, name] of text.matchAll(/^func (Test\w+)\(/gmu)) names.add(name ?? '')
  }
  return names
}

const debtOf = (id: string): string => {
  const file = `docs/instructions/tech-debt/${id}.md`
  assert.ok(existsSync(join(root, file)), `${id} has no file`)
  return read(file)
}

const status = (debt: string): string => /^status: "(\w+)"$/mu.exec(debt)?.[1] ?? ''

const packetPairs: Record<string, string[]> = {
  'H-1': ['D-01M804CYWCSSZZMPNCRX7W82SW', 'D-01M804DFECDR5Q40VESC8T30QP'],
  'H-2': ['D-01M804D0BTDHNZV2VWP6311C5X', 'D-01M804E5NWEQYR0DA45C148TZM'],
  'H-3': ['D-01M804D1S4H6YWGZCNEBP3GVG6', 'D-01M804E71Z171104N1H374T0T4'],
  'H-4': ['D-01M804D35EW783QHK5PRYFWQQD', 'D-01M804E8F6M9YE609ZR1H1PGQM'],
  'H-5': ['D-01M804D4J3276TM96P7MKQNHVS', 'D-01M804E9VS1S3MWM4M52ND3BTC'],
  'H-6': ['D-01M804D5Z989QM64DTFEH2E5KN', 'D-01M804EBAS8HWT7CFSTHFED9ZA'],
  'H-7': ['D-01M804D7BEA2ZJCS6ZJ36Q6D5N', 'D-01M804ECPVTZK6ECFZQJXTYYX9'],
  'H-8': ['D-01M804D8RKWKJZ0FMZ3MYJMZYH', 'D-01M804EE5BDMZM6JE0EPQV76MA'],
  'H-9': ['D-01M804DA49FV3MR95G82CS65SJ', 'D-01M804EFHY0AX34CV6EWCE9HV5'],
  'M-1': ['D-01M804FB1Z9REWXV6NAD9FN6W1'],
  'M-2': ['D-01M804FCE6AHGFYERX9PMWJH8H'],
  'M-3': ['D-01M804FDX9N331RMSH0D4N6WVR'],
  'M-4': ['D-01M804FFBQB6H5DX2ZN93RT9B9'],
  'M-5': ['D-01M804FGR2XCNG5E06N3PWY81Y'],
  'M-6': ['D-01M804FJ5YZ1DH3CQKXJ592RG0'],
  'M-7': ['D-01M804FKJJG69MBADJ6E66HH8P'],
  'M-8': ['D-01M804FMYWK6MJCHX5GPSPB4PQ'],
  'M-9': ['D-01M804FPBCE57TP6NT4E6W2FSC'],
  'M-10': ['D-01M804FQTG8CMX3144RGYTVM0G'],
  'M-11': ['D-01M804FS6ED4WEVD1E17TBRSQJ'],
}

const buildPackets = [
  'D-01M8057RKY0KHRJZGKV8RNV1J4',
  'D-01M8057SVG31F9YWNNRWK96S6D',
  'D-01M8057V2BD0DQ0C53SZYMTGBY',
  'D-01M805F60STA7HWKZMXGQ1PSDP',
  'D-01M805G9W4HNPPPQZS0BA54WVN',
  'D-01M805H41VY0A4A09QAA46M5G1',
  'D-01M8060G649MCC6D3P4213JQZP',
  'D-01M8060HXRHBP3ANX50364RMRV',
  'D-01M8060KGTTSHN483HQ38HKDTP',
  'D-01M8060N47Y667M3QS5AH2J7CB',
  'D-01M8060PR19258XG5HH7M12DZM',
  'D-01M8097PFHPHTQBHH12YMGEZBG',
  'D-01M809MZE1QQCSR2WJHTJ3WZC2',
  'D-01M809NFCRBS6J9795C4K9H0PK',
  'D-01M80AAEGZMVCFMMR6606R9B4R',
  'D-01M80AMRHGPME1JMK2B19YFMCF',
  'D-01M80ARNB8C2E9JP3SE4DEVWHX',
  'D-01M80B197MF8PA2YEX9GWREBN3',
  'D-01M80CBH4J09MYD2MRJ2XPSC8W',
]

const checkedFiles = [
  remaining,
  'docs/decisions-during-build.md',
  'docs/instructions/store/README.md',
  'docs/instructions/connections/README.md',
  'docs/instructions/brain/README.md',
  'docs/design/learning-loop.md',
  'docs/drivers/aws.md',
  'docs/modules/learning/index/summary.md',
  'docs/modules/brain/index/summary.md',
  'docs/site-map/journeys/momo-proposals.md',
  'docs/site-map/journeys/brain-see-board.md',
]

// @obligation AC-111
void test('AC-111: remaining-build.md closes O6 and O7 and records O3 by its procedure and its pending run', () => {
  const text = read(remaining)
  const o6 = rowOf(text, 'O6')
  assert.match(o6, /Closed on 22 November 2026: cosign/u)
  assert.match(o6, /D-01M8057RKY0KHRJZGKV8RNV1J4/u)
  assert.match(o6, /TestAPushedImageIsSignedAndVerifiedInTheRegistry/u)
  const o7 = rowOf(text, 'O7')
  assert.match(o7, /Closed on 22 November 2026/u)
  assert.match(o7, /empty tenant/u)
  assert.match(o7, /BAORI_TENANT/u)
  const o3 = rowOf(text, 'O3')
  assert.match(o3, /TestSandboxDynamoTTLLag/u)
  assert.match(o3, /48 hours/u)
  assert.match(o3, /Floci dry run: a largest lag of 60 seconds/u)
  assert.match(o3, /Sandbox run on AWS: pending/u)
  assert.match(o3, /D-01M80CBH4J09MYD2MRJ2XPSC8W/u)
  const debtId = /(TD-[0-9A-Z]{26})/u.exec(o3)?.[1]
  assert.ok(debtId !== undefined, 'the O3 row names no tech debt entry')
  assert.equal(status(debtOf(debtId)), 'open')
  assert.match(debtOf(debtId), /TestSandboxDynamoTTLLag/u)
  assert.match(read('docs/drivers/aws.md'), new RegExp(debtId, 'u'))
})

// @obligation AC-111
void test('AC-111: B21, E2 and each H item carry a Today line, and the stale schema version is gone', () => {
  const text = read(remaining)
  assert.match(text, /Built on 22 November 2026: the DynamoDB desk on AWS passes the same suite/u)
  assert.match(text, /signs the image's cosign simple-signing payload/u)
  assert.match(text, /Built on 22 November 2026: an image pushed to a local registry:2/u)
  assert.doesNotMatch(text, /schema version 9, migrations forward/u)
  assert.match(text, /schema version 14, migrations forward on start/u)
  for (const heading of ['### H1.', '### H2.', '### H3.', '### H4.']) {
    assert.match(todayLine(text, heading), /built on 22 November 2026|followed/u)
  }
})

// @obligation AC-111
void test('AC-111: every test a Today line or a store page names exists in the Go tests', () => {
  const text = read(remaining)
  const named = new Set<string>()
  const sources = [
    ...['### H1.', '### H2.', '### H3.', '### H4.'].map((heading) => todayLine(text, heading)),
    read('docs/instructions/store/README.md'),
    read('docs/instructions/connections/README.md'),
    rowOf(text, 'O3'),
    rowOf(text, 'O6'),
  ]
  for (const source of sources) {
    for (const [, name] of source.matchAll(/`(Test[A-Za-z0-9]+)`/gu)) named.add(name ?? '')
  }
  const known = goTestNames()
  assert.ok(named.size > 40, `only ${String(named.size)} tests are named`)
  for (const name of named)
    assert.ok(known.has(name), `${name} is named in the docs and is not a Go test`)
})

// @obligation AC-111
void test('AC-111: sections 12.2 and 12.3 mark each item ruled with its packet ids', () => {
  const text = read(remaining)
  for (const [key, ids] of Object.entries(packetPairs)) {
    const row = rowOf(text, key)
    assert.match(row, /Ruled 21 November 2026/u, `${key} is not marked ruled`)
    for (const id of ids) assert.ok(row.includes(id), `${key} lacks ${id}`)
  }
  for (const key of ['H-8', 'H-9', 'M-8']) assert.match(rowOf(text, key), /deferred/u)
  assert.match(rowOf(text, 'M-11'), /still open/u)
})

// @obligation AC-111
void test('AC-111: the decisions log has the 2026-11-22 section with every packet of this change', () => {
  const text = read('docs/decisions-during-build.md')
  const heading = `## 2026-11-22: remaining build, framework, Momo and the Brain (${change})`
  const start = text.indexOf(heading)
  assert.ok(start >= 0, 'the section is missing')
  assert.equal(text.indexOf(heading, start + 1), -1)
  const section = text.slice(start)
  const ids = [...buildPackets, ...Object.values(packetPairs).flat()]
  for (const id of ids) assert.ok(section.includes(id), `${id} is not in the section`)
  assert.match(section, /Edits to earlier suites \(logged under NFR-8\)/u)
})

// @obligation AC-111
void test('AC-111: the store README has schema versions 13 and 14', () => {
  const text = read('docs/instructions/store/README.md')
  assert.match(text, /^## Console sign-in \(version 13\)$/mu)
  assert.match(text, /^## Learning, versions and the picture \(version 14\)$/mu)
  assert.match(text, /`runs\.tenant`/u)
  assert.match(text, /`entry_versions`/u)
  assert.match(text, /`brain_things`/u)
  assert.match(text, /version 14 holds learned entries/u)
})

// @obligation AC-111
void test('AC-111: the two tech debt entries are closed by this change, and the cache and O3 entries are open', () => {
  for (const id of ['TD-01M70H53JG3PHFSRKF1N0XNM0T', 'TD-01M7RTMJQXWC9DDBGK4YD9F5KS']) {
    const debt = debtOf(id)
    assert.equal(status(debt), 'closed', id)
    assert.match(debt, new RegExp(`closed_reason: "Closed by change ${change}`, 'u'))
  }
  const closed = debtOf('TD-01M70H53JG3PHFSRKF1N0XNM0T')
  const cache = /split into (TD-[0-9A-Z]{26})/u.exec(closed)?.[1]
  assert.ok(cache !== undefined, 'the closing text names no cache entry')
  assert.equal(status(debtOf(cache)), 'open')
  assert.match(debtOf(cache), /cache/iu)
})

// @obligation AC-111
void test('AC-111: the journeys and the module pages exist, link to files that exist and name tests that exist', () => {
  for (const file of checkedFiles) {
    assert.ok(existsSync(join(root, file)), `${file} is missing`)
    const text = read(file)
    assert.ok(!text.includes(emDash), `${file} holds an em dash`)
    for (const [, link] of text.matchAll(/\]\(([^)#]+)\)/gu)) {
      if (link === undefined || link.startsWith('http')) continue
      assert.ok(
        existsSync(join(root, dirname(file), link)),
        `${file} links to ${link}, which is missing`,
      )
    }
  }
  for (const journey of [
    'docs/site-map/journeys/momo-proposals.md',
    'docs/site-map/journeys/brain-see-board.md',
  ]) {
    const paths = [...read(journey).matchAll(/`((?:runtime|packages)\/[^`]+)`/gu)].map(
      (m) => m[1] ?? '',
    )
    assert.ok(paths.length >= 6, `${journey} names few guards`)
    for (const path of paths)
      assert.ok(existsSync(join(root, path)), `${journey} names ${path}, which is missing`)
  }
  assert.match(
    read('docs/modules/learning/index/summary.md'),
    /\.\.\/\.\.\/brain\/index\/summary\.md/u,
  )
  assert.match(
    read('docs/modules/brain/index/summary.md'),
    /\.\.\/\.\.\/learning\/index\/summary\.md/u,
  )
})

/** Every row of a journey's table names a guard that exists. */
function guardedRows(part: string, name: string): void {
  const rows = part.split('\n').filter((line) => /^\| (?!-|When|Step)/u.test(line))
  assert.ok(rows.length >= 4, `${name} has few rows`)
  for (const row of rows) {
    const paths = [...row.matchAll(/`((?:runtime|packages|test)\/[^`]+)`/gu)]
    assert.ok(paths.length > 0, `no guard in ${row.slice(0, 120)}`)
    for (const [, path = ''] of paths) assert.ok(existsSync(join(root, path)), path)
  }
}

/** The three journeys of the launch development work, each with words its steps and its refusals must hold. */
const launchJourneys = {
  'emergency-stop-and-undo': {
    steps: [/flag is written first/u, /10 copies plus 8/u, /earlier cap comes back first/u],
    refusals: [/not a stop: press again/u, /Egret can stop and never restart/u],
  },
  'key-enrolment-and-signing': {
    steps: [/baori key:presence/u, /--presence-key/u, /shows what is signed/u],
    refusals: [/changed by others/u, /cancels, or 60 seconds/u, /key is in software/u],
  },
  'budget-answer': {
    steps: [/Raise the limit, Finish this step, and Stop/u, /ends the run as stopped/u],
    refusals: [/worst case of the step does not fit/u, /the run moved on/u],
  },
} as const

// @obligation AC-151
void test('AC-151: every new Today line of the launch development names a test that exists', () => {
  const start = '- **Today (change 01MB37BD0HW1KNX762YG2NNEKX, 31 December 2026):**'
  const lines = read(remaining)
    .split('\n')
    .filter((line) => line.startsWith(start))
  assert.equal(lines.length, 10)
  const known = goTestNames()
  for (const line of lines) {
    const names = [...line.matchAll(/`(Test[A-Za-z0-9]+)`/gu)].map((match) => match[1] ?? '')
    assert.ok(names.length > 0, `no test is named in ${line.slice(0, 160)}`)
    for (const name of names) assert.ok(known.has(name), `${name} is no Go test`)
    for (const [, id = ''] of line.matchAll(/(TD-[0-9A-Z]{26})/gu))
      assert.equal(status(debtOf(id)), 'open', id)
  }
})

// @obligation AC-151
void test('AC-151: the store schema version of the remaining build is still 14, as the runtime has it', () => {
  assert.match(read(remaining), /schema version 14, migrations forward on start/u)
  assert.doesNotMatch(read(remaining), /schema version 1[5-9]/u)
  assert.match(
    read('runtime/internal/store/postgres/ddl.go'),
    /learntable\.Version14Steps\("BIGINT"\),\n\t\}\n\}/u,
  )
})

// @obligation AC-151
void test('AC-151: the three journeys hold their steps and refusals, each guarded by a file that exists', () => {
  for (const [name, { steps, refusals }] of Object.entries(launchJourneys)) {
    const text = read(`docs/site-map/journeys/${name}.md`)
    assert.ok(!text.includes(emDash), `${name} holds an em dash`)
    const [told = '', refused = ''] = text.split('\n## Refusals\n')
    for (const step of steps) assert.match(told, step, name)
    for (const refusal of refusals) assert.match(refused, refusal, name)
    for (const part of [told, refused]) guardedRows(part, name)
  }
})
