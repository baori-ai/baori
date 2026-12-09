import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

// The scan rule. The connector and install path is every non-test Go file under runtime/cmd/connector and
// runtime/internal/egret (all folders, including setup and passkey). Comments are removed first. A setting is a whole
// string literal that is exactly BAORI_ then capitals, digits and underscores: a name inside a longer sentence is
// prose, not a read. A setting read through egret.Secret / Secret also reads its _FILE form, and the table's file
// form column must name exactly those.

const root = join(import.meta.dirname, '..')
const scanned = ['runtime/cmd/connector', 'runtime/internal/egret']
const docPath = join(root, 'docs/drivers/server.md')

function goFiles(dir: string): string[] {
  return readdirSync(join(root, dir), { withFileTypes: true }).flatMap((entry) => {
    const path = `${dir}/${entry.name}`
    if (entry.isDirectory()) return goFiles(path)
    return entry.name.endsWith('.go') && !entry.name.endsWith('_test.go') ? [path] : []
  })
}

// withoutComments keeps strings, raw strings and runes whole and drops // and /* */ comments.
const goToken = /("(?:\\.|[^"\\\n])*"|`[^`]*`|'(?:\\.|[^'\\\n])*')|\/\/[^\n]*|\/\*[\s\S]*?\*\//g
function withoutComments(source: string): string {
  return source.replace(goToken, (_all, kept: string | undefined) => kept ?? '')
}

const sources = scanned
  .flatMap(goFiles)
  .map((path) => withoutComments(readFileSync(join(root, path), 'utf8')))
const code = sources.join('\n')

const readSettings = new Set([...code.matchAll(/"(BAORI_[A-Z0-9_]+)"/g)].map((m) => m[1] ?? ''))

const constants = new Map(
  [...code.matchAll(/(\w+)\s*=\s*"(BAORI_[A-Z0-9_]+)"/g)].map((m) => [m[1] ?? '', m[2] ?? '']),
)
const secretSettings = new Set(
  [...code.matchAll(/\bSecret\(\s*[\w.]+\s*,\s*("BAORI_[A-Z0-9_]+"|\w+)\s*\)/g)].map((m) => {
    const arg = m[1] ?? ''
    return arg.startsWith('"') ? arg.slice(1, -1) : (constants.get(arg) ?? '')
  }),
)

// secretNames is secretfile.Names: every secret setting the connector checks before it starts and reads with _FILE.
const secretfileSource = readFileSync(
  join(root, 'runtime/internal/egret/secretfile/secretfile.go'),
  'utf8',
)
const namesBlock =
  /func Names\(\) \[\]string \{\s*return \[\]string\{([^}]*)\}/.exec(secretfileSource)?.[1] ?? ''
const secretNames = new Set(
  [...namesBlock.matchAll(/"(BAORI_[A-Z0-9_]+)"/g)].map((m) => m[1] ?? ''),
)

interface Row {
  setting: string
  install: string
  fileForm: string
  does: string
}

const doc = readFileSync(docPath, 'utf8')
const section = doc.slice(doc.indexOf('### Server settings'))

const rows: Row[] = section
  .split('\n')
  .filter((line) => /^\| `BAORI_[A-Z0-9_]+`/.test(line))
  .map((line) => {
    const cells = line.split('|').map((cell) => cell.trim())
    return {
      setting: (cells[1] ?? '').replaceAll('`', ''),
      install: cells[2] ?? '',
      fileForm: cells[3] ?? '',
      does: cells[4] ?? '',
    }
  })

const tableSettings = new Set(rows.map((row) => row.setting))

// @obligation AC-20
void test('AC-20: the settings table equals the BAORI_* the connector code reads, both ways', () => {
  assert.ok(readSettings.size > 30, 'the scan found too few settings; the scan rule is broken')
  const missing = [...readSettings].filter((s) => !tableSettings.has(s)).sort()
  const stale = [...tableSettings].filter((s) => !readSettings.has(s)).sort()
  assert.deepEqual(
    missing,
    [],
    `read in code but missing from the table in docs/drivers/server.md: ${missing.join(', ')}`,
  )
  assert.deepEqual(
    stale,
    [],
    `listed in the table but no longer read by the code: ${stale.join(', ')}`,
  )
  assert.equal(tableSettings.size, rows.length, 'a setting is listed twice')
  const withFile = new Set(rows.filter((row) => row.fileForm === 'yes').map((row) => row.setting))
  assert.deepEqual(
    [...withFile].sort(),
    [...secretNames].sort(),
    'the file form column must name exactly secretfile.Names',
  )
})

// @obligation AC-21
void test('AC-21: the origin and the public address are required rows and compose sets every required row', () => {
  const required = rows.filter((row) => row.install === 'Required')
  const names = required.map((row) => row.setting)
  assert.ok(names.includes('BAORI_CONNECTOR_ORIGIN'))
  assert.ok(names.includes('BAORI_CONNECTOR_PUBLIC_ADDR'))
  const compose = readFileSync(join(root, 'docker/compose.yaml'), 'utf8')
  const start = compose.indexOf('\n  connector:\n')
  assert.ok(start > 0, 'no connector service in docker/compose.yaml')
  const rest = compose.slice(start + 1)
  const end = rest.slice(1).search(/\n {2}\S/)
  const service = rest.slice(0, end > 0 ? end + 1 : undefined)
  const unset = required.filter(
    (row) =>
      !new RegExp(`^\\s+${row.setting}${row.fileForm === 'yes' ? '(_FILE)?' : ''}:`, 'm').test(
        service,
      ),
  )
  assert.deepEqual(
    unset.map((row) => row.setting),
    [],
    'required settings docker/compose.yaml does not set on the connector service',
  )
})

// @obligation AC-22
void test('AC-22: the passkey verifier names BAORI_CONNECTOR_ORIGIN and the old name is gone', () => {
  const verifier = readFileSync(join(root, 'runtime/internal/egret/passkey/verifier.go'), 'utf8')
  const comment = verifier
    .split('\n')
    .filter((line) => line.trimStart().startsWith('//') && line.includes('BAORI_'))
  assert.ok(comment.some((line) => line.includes('BAORI_CONNECTOR_ORIGIN')))
  assert.match(verifier, /fmt\.Errorf\("BAORI_CONNECTOR_ORIGIN is %q/)
  const stray: string[] = []
  const walk = (dir: string): void => {
    for (const entry of readdirSync(join(root, dir), { withFileTypes: true })) {
      const path = `${dir}/${entry.name}`
      if (entry.isDirectory()) walk(path)
      else if (readFileSync(join(root, path), 'utf8').includes('BAORI_CONNECTOR_PUBLIC_ORIGIN'))
        stray.push(path)
    }
  }
  for (const dir of [
    'runtime/cmd',
    'runtime/internal',
    'runtime/guard',
    'runtime/connector',
    'docs/drivers',
    'docs/modules',
  ]) {
    if (existsSync(join(root, dir)) && statSync(join(root, dir)).isDirectory()) walk(dir)
  }
  assert.deepEqual(stray, [], 'BAORI_CONNECTOR_PUBLIC_ORIGIN is still named')
})

// @obligation AC-23
void test('AC-23: the Go deploy sets only the trust policy digest and the doc says so', () => {
  const act = withoutComments(readFileSync(join(root, 'runtime/cmd/deploy/act.go'), 'utf8'))
  const body = act.slice(act.indexOf('func settingsOf'), act.indexOf('func reach'))
  assert.match(body, /return map\[string\]string\{TrustPolicyKey: f\.FirstPolicyDigest\}/)
  assert.equal((body.match(/map\[string\]string\{/g) ?? []).length, 1)
  assert.match(act, /TrustPolicyKey\s*=\s*"BAORI_TRUST_POLICY_DIGEST"/)
  assert.match(
    section,
    /sets only `BAORI_TRUST_POLICY_DIGEST`; the install command carries the rest/,
  )
})

// @obligation AC-24
void test('AC-24: the digest row, the set-up page address and the proof key precedence are written', () => {
  const digest = rows.find((row) => row.setting === 'BAORI_ENROL_PROOF_KEY_SHA256')
  assert.ok(digest, 'no BAORI_ENROL_PROOF_KEY_SHA256 row')
  assert.equal(digest.fileForm, 'no')
  assert.match(digest.does, /quick-create link carries this digest, never the key/)
  assert.ok(section.includes('https://<BAORI_CONNECTOR_ORIGIN host>/_baori/v1/setup'))
  assert.ok(section.includes('SetupPageUrl'))
  assert.match(
    section,
    /`BAORI_ENROL_PROOF_KEY` \(env or `_FILE`\) wins, and no set-up page is served/,
  )
  assert.match(section, /sha256 that differs stops the start/)
  assert.match(section, /without `BAORI_CONNECTOR_PUBLIC_ADDR` stops the start/)
})

// @obligation AC-9
void test('AC-9: secretfile.Names covers every egret.Secret call site and the file form column', () => {
  assert.ok(secretNames.size >= 14, 'secretfile.Names was not found; the scan rule is broken')
  assert.ok(
    secretSettings.size >= 10,
    'the Secret call scan found too few reads; the scan rule is broken',
  )
  assert.ok(!secretSettings.has(''), 'a Secret call names a setting the scan cannot resolve')
  const unlisted = [...secretSettings].filter((name) => !secretNames.has(name)).sort()
  assert.deepEqual(unlisted, [], 'read through egret.Secret but missing from secretfile.Names')
  const withFile = rows.filter((row) => row.fileForm === 'yes').map((row) => row.setting)
  assert.deepEqual(withFile.sort(), [...secretNames].sort())
  for (const name of [
    'BAORI_ERASE_SALT',
    'BAORI_LOCATION_ROLE_ARN',
    'BAORI_LOCATION_EXTERNAL_ID',
    'BAORI_EGRET_SETTINGS_DATABASE_URL',
  ]) {
    assert.equal(
      rows.find((row) => row.setting === name)?.fileForm,
      'yes',
      `${name} has no file form row`,
    )
  }
  assert.match(
    section,
    /a `_FILE` path that is missing, a folder, unreadable or empty stops the start/,
  )
  assert.match(section, /set both directly and as `_FILE` stops the start/)
  const journey = readFileSync(join(root, 'docs/site-map/journeys/connector-enrolment.md'), 'utf8')
  assert.match(journey, /secret setting.*stops the start/)
  assert.ok(journey.includes('runtime/internal/egret/secretfile/secretfile_test.go'))
  assert.ok(
    journey.includes('BAORI_LOCATION_ROLE_ARN') && journey.includes('BAORI_LOCATION_EXTERNAL_ID'),
  )
})

// @obligation AC-8
void test('AC-8: road_start reads the erase salt through egret.Secret', () => {
  const roadStart = withoutComments(
    readFileSync(join(root, 'runtime/cmd/connector/road_start.go'), 'utf8'),
  )
  assert.match(roadStart, /salt:\s+\[\]byte\(egret\.Secret\(env, eraseSaltSetting\)\)/)
  assert.doesNotMatch(roadStart, /\benv\(eraseSaltSetting\)/)
  assert.ok(secretSettings.has('BAORI_ERASE_SALT') && secretNames.has('BAORI_ERASE_SALT'))
})
