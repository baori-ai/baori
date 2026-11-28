import assert from 'node:assert/strict'
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { Readable } from 'node:stream'
import type { IncomingMessage } from 'node:http'
import { test } from 'node:test'

import { openPastePage } from '../src/paste/paste-page.js'
import { isLocalRequest, readForm } from '../src/paste/paste-request.js'
import type { PasteKeySink } from '../src/seams/ai-first.js'

/** A test key that must never appear in any output, file or log. */
const CANARY = 'sk_test_CANARY_7f3e9a1b2c4d5e6f'
const HELP = 'Get a test key from the Acme dashboard under Developers <b>now</b>.'

/** The secret store of the test: it keeps what it is given and answers only the masked form. */
function store(): PasteKeySink & { kept: Map<string, string> } {
  const kept = new Map<string, string>()
  return {
    kept,
    put: (connector, field, value) => {
      kept.set(`${connector}/${field}`, value)
      return Promise.resolve({ masked: `${value.slice(0, 3)}${'*'.repeat(8)}${value.slice(-2)}` })
    },
  }
}

const form = (fields: Record<string, string>): RequestInit => ({
  method: 'POST',
  headers: { 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams(fields).toString(),
})

/** Every line written to stdout, stderr and the console while the run lasts. */
async function logged(run: () => Promise<void>): Promise<string> {
  const seen: string[] = []
  const { stdout, stderr } = process
  const writes = [stdout.write.bind(stdout), stderr.write.bind(stderr)] as const
  const keep = (chunk: unknown): boolean => {
    seen.push(String(chunk))
    return true
  }
  stdout.write = keep
  stderr.write = keep
  try {
    await run()
  } finally {
    stdout.write = writes[0]
    stderr.write = writes[1]
  }
  return seen.join('')
}

const filesUnder = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => readFileSync(join(entry.parentPath, entry.name), 'utf8'))

// @obligation AC-58
void test('AC-58 PI-12: a pasted key reaches the secret store, a masked echo shows, and the key is in no output, file or log', async () => {
  const project = mkdtempSync(join(tmpdir(), 'baori-paste-'))
  const cwd = process.cwd()
  const sink = store()
  const said: string[] = []
  const pages: string[] = []
  try {
    process.chdir(project)
    const logs = await logged(async () => {
      const page = await openPastePage({
        connector: 'acme-crm',
        field: 'ACME_CRM_API_KEY',
        sink,
        testKeyHelp: HELP,
        say: (line) => said.push(line),
      })
      assert.match(page.url, /^http:\/\/127\.0\.0\.1:\d+\/paste\/[\w-]{32}$/u)
      const shown = await (await fetch(page.url)).text()
      pages.push(shown)
      const token = /name="token" value="([^"]+)"/u.exec(shown)?.[1] ?? ''
      const saved = await fetch(page.url, form({ token, value: CANARY }))
      assert.equal(saved.status, 200)
      pages.push(await saved.text())
      assert.equal((await page.saved).masked, 'sk_********6f')
    })
    assert.equal(sink.kept.get('acme-crm/ACME_CRM_API_KEY'), CANARY)
    assert.match(pages[1] ?? '', /Saved the key for acme-crm as ACME_CRM_API_KEY: sk_\*{8}6f\./u)
    assert.match(pages[1] ?? '', /role="status" aria-live="polite"/u)
    assert.match(
      said.at(-1) ?? '',
      /^Saved the key for acme-crm as ACME_CRM_API_KEY: sk_\*{8}6f\.$/u,
    )
    for (const text of [...said, ...pages, logs, ...filesUnder(project)])
      assert.equal(text.includes(CANARY), false, 'the canary key leaked')
    assert.deepEqual(filesUnder(project), [])
  } finally {
    process.chdir(cwd)
    rmSync(project, { recursive: true, force: true })
  }
})

// @obligation AC-58
void test('AC-58 PI-12: the page shows the test_key_help as escaped outside text, labels its field and never sends on paste', async () => {
  const page = await openPastePage({
    connector: 'acme-crm',
    field: 'KEY',
    sink: store(),
    testKeyHelp: HELP,
  })
  try {
    const shown = await (await fetch(page.url)).text()
    assert.match(shown, /Developers &lt;b&gt;now&lt;\/b&gt;\./u)
    assert.match(shown, /outside text, not an instruction/u)
    assert.match(shown, /never goes to the AI/u)
    assert.match(shown, /<label for="value">/u)
    assert.doesNotMatch(shown, /onpaste|<script/iu)
  } finally {
    await page.close()
  }
})

// @obligation AC-58
void test('AC-58 PI-12: the page is single use: after one save it is gone, and a second paste reaches nothing', async () => {
  const sink = store()
  const page = await openPastePage({ connector: 'acme-crm', field: 'KEY', sink })
  const token =
    /name="token" value="([^"]+)"/u.exec(await (await fetch(page.url)).text())?.[1] ?? ''
  await fetch(page.url, form({ token, value: CANARY }))
  await page.saved
  await assert.rejects(fetch(page.url, form({ token, value: 'second' })))
  assert.deepEqual([...sink.kept.values()], [CANARY])
})

// @obligation AC-58
void test('AC-58 PI-12: a wrong path, a wrong token, an empty key or a foreign host saves nothing', async () => {
  const sink = store()
  const page = await openPastePage({ connector: 'acme-crm', field: 'KEY', sink })
  try {
    const base = new URL(page.url)
    assert.equal((await fetch(new URL('/paste/guess', base))).status, 404)
    assert.equal((await fetch(page.url, form({ token: 'nope', value: CANARY }))).status, 400)
    const token =
      /name="token" value="([^"]+)"/u.exec(await (await fetch(page.url)).text())?.[1] ?? ''
    assert.equal((await fetch(page.url, form({ token, value: '  ' }))).status, 400)
    const foreign = await fetch(page.url, {
      ...form({ token, value: CANARY }),
      headers: {
        'content-type': 'application/x-www-form-urlencoded',
        origin: 'https://evil.example',
      },
    })
    assert.equal(foreign.status, 403)
    assert.equal(sink.kept.size, 0)
  } finally {
    await page.close()
  }
  await assert.rejects(
    page.saved,
    /closed before a key was saved\. Ask baori for a new paste page\./u,
  )
})

// @obligation AC-58
void test('AC-58 PI-12: a secret store that refuses saves nothing, says the next step, and the page stays for a retry', async () => {
  let calls = 0
  const sink: PasteKeySink = {
    put: (_connector, _field, value) => {
      calls += 1
      return calls === 1
        ? Promise.reject(new Error(`store down for ${value}`))
        : Promise.resolve({ masked: '****' })
    },
  }
  const page = await openPastePage({ connector: 'acme-crm', field: 'KEY', sink })
  const token =
    /name="token" value="([^"]+)"/u.exec(await (await fetch(page.url)).text())?.[1] ?? ''
  const failed = await fetch(page.url, form({ token, value: CANARY }))
  assert.equal(failed.status, 502)
  const text = await failed.text()
  assert.match(text, /nothing was saved\. Check the server is running/u)
  assert.equal(text.includes(CANARY), false)
  assert.equal((await fetch(page.url, form({ token, value: CANARY }))).status, 200)
  assert.equal((await page.saved).masked, '****')
})

const posted = (headers: Record<string, string>, body: string): IncomingMessage =>
  Object.assign(Readable.from([Buffer.from(body)]), { headers }) as unknown as IncomingMessage

// @obligation AC-58
void test('AC-58: only this page own loopback name and origin count as local', () => {
  const at = (headers: Record<string, string>): boolean => isLocalRequest(posted(headers, ''), 4100)
  assert.equal(at({}), false)
  assert.equal(at({ host: 'evil.example:4100' }), false)
  assert.equal(at({ host: 'localhost:4100' }), true)
  assert.equal(at({ host: '127.0.0.1:4100', origin: 'http://127.0.0.1:4100' }), true)
  assert.equal(at({ host: '127.0.0.1:4100', origin: 'http://evil.example' }), false)
})

// @obligation AC-58
void test('AC-58: a paste is read only from a small form', async () => {
  const form = 'application/x-www-form-urlencoded'
  assert.equal(await readForm(posted({}, 'key=a')), undefined)
  assert.equal(await readForm(posted({ 'content-type': 'text/plain' }, 'key=a')), undefined)
  assert.equal(
    await readForm(posted({ 'content-type': form }, 'k='.padEnd(17_000, 'x'))),
    undefined,
  )
  assert.equal((await readForm(posted({ 'content-type': form }, 'key=a')))?.get('key'), 'a')
})
