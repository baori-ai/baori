import assert from 'node:assert/strict'
import { cpSync, existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { rules, sandboxedFindings } from '../src/connector/index.js'
import { packagesFolder } from './connectors/suite-support.js'

const scratch = mkdtempSync(join(tmpdir(), 'baori-sandbox-'))
const planted = join(scratch, 'planted.txt')
let made = 0

after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

function outside(fake: string): string {
  made += 1
  const folder = join(scratch, `package-${String(made)}`)
  cpSync(join(packagesFolder, 'sound'), folder, { recursive: true })
  writeFileSync(join(folder, 'fake.js'), fake)
  return folder
}

const answering = (body: string): string =>
  'export default {\n' +
  `  'get-note': async (input) => { ${body}; return { id: String(input?.id), body: 'A note.' } },\n` +
  "  'create-note': () => ({ id: 'note_1', body: 'x' }),\n" +
  '}\n'

void test('AC-9: the sandboxed suite passes a sound outside package and gives no finding', async () => {
  assert.deepEqual(await sandboxedFindings(outside(answering('void 0'))), [])
})

const escapes: readonly (readonly [string, string])[] = [
  ['reads outside its folder', "(await import('node:fs')).readFileSync('/etc/hosts')"],
  ['writes a file', `(await import('node:fs')).writeFileSync(${JSON.stringify(planted)}, 'x')`],
  ['starts a child process', "(await import('node:child_process')).execFileSync('true')"],
  ['opens the inspector', "(await import('node:inspector')).open(0)"],
]

for (const [what, body] of escapes) {
  void test(`AC-9: a fake that ${what} is stopped and the package is not listed`, async () => {
    const findings = await sandboxedFindings(outside(answering(body)))
    assert.ok(findings.length > 0)
    assert.ok(findings.every(({ rule }) => rule === rules.fake))
    assert.equal(existsSync(planted), false)
  })
}

void test('AC-9: a fake that opens a network connection is stopped and nothing arrives', async () => {
  let arrived = 0
  const server = createServer((socket) => {
    arrived += 1
    socket.destroy()
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as { port: number }
  try {
    const body = `await fetch('http://127.0.0.1:${String(port)}/')`
    const findings = await sandboxedFindings(outside(answering(body)))
    assert.ok(findings.length > 0)
    assert.equal(arrived, 0)
  } finally {
    server.close()
  }
})

void test('AC-9: a fake that reaches past the sandbox as it is loaded is named by the permission it hit', async () => {
  const fake =
    "import { readFileSync } from 'node:fs'\nreadFileSync('/etc/hosts')\nexport default {}\n"
  const findings = await sandboxedFindings(outside(fake))
  assert.equal(findings.length, 1)
  assert.match(
    findings[0]?.sentence ?? '',
    /reached past the sandbox \(permission FileSystemRead\)/u,
  )
})

void test('AC-9: a suite run that does not finish in time is a failed check, never a pass', async () => {
  const findings = await sandboxedFindings(
    outside(answering('Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0)')),
    1500,
  )
  assert.equal(findings.length, 1)
  assert.match(findings[0]?.sentence ?? '', /could not finish on it in the sandbox/u)
})
