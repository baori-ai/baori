import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const log = readFileSync(join(root, 'docs/decisions-during-build.md'), 'utf8')
const HEADING =
  '## 2026-12-31: every development item of the launch issue, the rulings (change 01MB37BD0HW1KNX762YG2NNEKX)'
const REASONS = [
  'Scalability',
  'Maintenance',
  'Cost, us and customers',
  'Ease of use',
  'Security, us and customers',
] as const

const start = log.indexOf(HEADING)
const after = log.slice(start + HEADING.length)
const end = after.search(/\n## /u)
const section = end < 0 ? after : after.slice(0, end)

/** The text under one heading of the section. */
function under(heading: string): string {
  const at = section.indexOf(`\n### ${heading}`)
  assert.ok(at >= 0, `the section has no part "${heading}"`)
  const rest = section.slice(at + 4)
  const next = rest.indexOf('\n### ')
  return next < 0 ? rest : rest.slice(0, next)
}

/** Each ruling of a part: its first line and the reasons under it. */
const rulings = (part: string): string[] =>
  part
    .split(/\n(?=- )/u)
    .slice(1)
    .map((ruling) => ruling.trim())

function complete(ruling: string): void {
  const [said = '', ...reasons] = ruling.split('\n').filter((line) => line.trim() !== '')
  for (const [at, name] of REASONS.entries())
    assert.match(reasons[at] ?? '', new RegExp(`^  - _${name}:_ \\S`, 'u'), said.slice(0, 120))
}

void test('AC-152: the section is there once, and says who ruled', () => {
  assert.ok(start >= 0)
  assert.equal(log.indexOf(HEADING, start + 1), -1)
  assert.match(section, /delegated the decisions of this change to the paqad chief architect/u)
  assert.match(section, /`responded_by: human`; that field is wrong for them/u)
  assert.doesNotMatch(section, new RegExp(String.fromCharCode(0x2014), 'u'))
})

void test('AC-152: each of the 22 rulings is there in its own words with all five reasons', () => {
  const chief = rulings(under('The rulings of the chief'))
  for (let n = 1; n <= 22; n += 1) {
    const id = `Q${String(n).padStart(2, '0')}`
    const found = chief.filter((ruling) => ruling.startsWith(`- **${id}, `))
    assert.equal(found.length, 1, id)
    complete(found[0] ?? '')
  }
  for (const ruling of chief) complete(ruling)
})

void test('AC-152: the answers of the owner and the three packets are there with all five reasons', () => {
  const owner = rulings(under("The owner's own answers"))
  assert.equal(owner.length, 5)
  assert.match(owner[0] ?? '', /^- \*\*X1, images\.\*\*.*deletes no image/u)
  assert.match(owner[1] ?? '', /^- \*\*X2, .*the console stays reachable/u)
  for (const ruling of owner) complete(ruling)

  const packets = rulings(under('The three packets'))
  assert.equal(packets.length, 3)
  for (const id of [
    'D-01MB39QWYA3KJ3TDJ1QBTNCADZ',
    'D-01MB39QWZ0DAZJR19VEVVBDVS1',
    'D-01MB39QWZK46KY2MSS6CSGD69Y',
  ])
    assert.equal(packets.filter((ruling) => ruling.startsWith(`- **${id}, `)).length, 1, id)
  for (const ruling of packets) complete(ruling)
})

void test('AC-152: every choice made while building has all five reasons, and the edited suites are listed', () => {
  const choices = rulings(under('Choices made while building'))
  assert.ok(choices.length > 140, `only ${String(choices.length)} choices`)
  for (const ruling of choices) complete(ruling)
  assert.match(under('Earlier suites'), /Earlier suites edited \(logged under NFR-8\)/u)
})

void test('AC-152: the choices of the last proofs have all five reasons too, and name the suites they edited', () => {
  const last = under('Choices made while the last proofs ran')
  const choices = rulings(last.slice(0, last.indexOf('**Earlier suites edited')))
  assert.equal(choices.length, 4)
  for (const ruling of choices) complete(ruling)
  assert.match(last, /\*\*Earlier suites edited in this last part:\*\*/u)
})

void test('AC-152: the ruling on live mode after a deploy has all five reasons', () => {
  const choices = rulings(under('Live mode on a deploy is told, not chosen'))
  assert.equal(choices.length, 1)
  for (const ruling of choices) complete(ruling)
})

void test('AC-152: the choices of the late review have all five reasons too, and name the suites they edited', () => {
  const late = under('What the late review of the launch changes added')
  const at = late.indexOf('**Earlier suites edited')
  assert.ok(at > 0, 'the edited suites are not listed')
  const choices = rulings(late.slice(0, at))
  assert.ok(choices.length >= 8, `only ${String(choices.length)} choices`)
  for (const ruling of choices) complete(ruling)
})

// @obligation AC-90
void test('AC-90: the comment of the emergency stop on AWS states the 10 lanes the console keeps, and the edit is logged', () => {
  const source = readFileSync(join(root, 'runtime/internal/drivers/aws/driver/deploy.go'), 'utf8')
  const comment = source.split('\n').find((line) => line.startsWith('// EmergencyStop '))
  assert.match(comment ?? '', /caps the function at the 10 lanes the console needs/u)
  assert.match(
    under('Earlier suites'),
    /`methods_test\.go` \(it pinned a cap of 0, now the console's 10\)/u,
  )
})
