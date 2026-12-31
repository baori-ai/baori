// @obligation AC-130
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { buildProject } from '../src/cli/build/build-project.js'
import { guardFiles, plansFolder } from '../src/cli/build/plans-folder.js'
import { devBearer } from '../src/cli/dev/dev-key.js'
import { buildGuard, startGuardProcess } from '../src/cli/guard-process.js'
import { main } from '../src/cli/main.js'
import { testEntries } from '../src/cli/test/test-entries.js'
import { startWorker } from '../src/worker/index.js'
import { keep } from './cli-support.js'
import { AGENT, command, ended, put, withAgent, withRuns } from './evals/support.js'

const live = ['test', '--evals', '--live', '--yes']

void test('AC-130: a failed run becomes a case with none of its personal values, and says what to check', () =>
  withAgent(async (root) => {
    const personal = { type: 'string', dataClass: 'personal' }
    const schema = {
      type: 'object',
      properties: {
        name: personal,
        kind: { $ref: '#/$defs/kind' },
        people: {
          type: 'array',
          items: { anyOf: [{ type: 'object', properties: { name: personal } }] },
        },
        age: { type: 'number', dataClass: 'personal' },
      },
      $defs: { kind: { type: 'string', enum: ['private', 'company'], dataClass: 'personal' } },
    }
    const input = {
      name: 'Femke Visser',
      kind: 'company',
      age: 47,
      people: [{ name: 'Joris Bakker' }],
      text: 'Mail femke@visser.nl or 0612345678; Femke Visser paid from NL91ABNA0417164300 (a+b). Joris saw it.',
      phone: 4111111111111111,
      meta: { 'joris@bakker.nl': { ok: true, none: null, size: 2 } },
    }
    const run = { agent: AGENT, status: 'failed', input }
    await withRuns({ R1: { run, plan: { input: schema } } }, async (url) => {
      const io = keep(root)
      assert.equal(await main(['eval:capture', 'R1', '--url', url], io), 0, io.errors.join('\n'))
      const file = `evals/${AGENT}/run-R1.yaml`
      assert.equal(io.lines[0], `Wrote ${file}`)
      assert.match(io.lines.join('\n'), /Before you commit it, check:/u)
      const text = readFileSync(join(root, file), 'utf8')
      const said = text.replaceAll(/^(id|created_at| {2}scanned_at): .*$/gmu, '')
      assert.doesNotMatch(said, /femke|visser|joris|bakker|0612345678|NL91|47|4111111111111111/iu)
      const written = parse(text) as {
        input: Record<string, unknown>
        scrub: { replaced: unknown[] }
      }
      assert.deepEqual(Object.keys(written.input), Object.keys(input))
      assert.equal(written.input.kind, 'private')
      assert.deepEqual(written.input.people, [{ name: 'made up' }])
      assert.ok(written.scrub.replaced.length > 1)
    })
    const ran = await command(root, ['test', '--evals'], () => ended(true))
    assert.equal(ran.code, 0, ran.errors.join('\n'))
    assert.match(ran.lines.join('\n'), /pass run-R1/u)
  }))

void test('AC-130: an unknown, an unfinished, an erased and an already captured run each get their own refusal and change nothing', () =>
  withAgent(async (root) => {
    const run = (status: string, input?: unknown) => ({
      run: { agent: AGENT, status, input },
      plan: { input: { type: 'object' } },
    })
    const runs = {
      waits: run('waiting', { text: 'a' }),
      done: run('completed', { text: 'a' }),
      erased: run('failed'),
      kept: run('failed', { text: 'a' }),
      other: { run: { agent: 'nobody', status: 'failed', input: {} } },
      wide: run(
        'failed',
        Object.fromEntries(Array.from({ length: 60 }, (_, at) => [`f${String(at)}`, 1])),
      ),
      bare: { run: { agent: AGENT, status: 'failed', input: { text: 'Femke Visser' } } },
      locked: 'locked',
    }
    await withRuns(runs, async (url) => {
      const capture = async (id: string) => {
        const io = keep(root)
        return { code: await main(['eval:capture', id, '--url', url, '--key', 'k'], io), io }
      }
      assert.equal((await capture('kept')).code, 0)
      const file = join(root, `evals/${AGENT}/run-kept.yaml`)
      put(root, `evals/${AGENT}/run-kept.yaml`, `${readFileSync(file, 'utf8')}# mine\n`)
      const before = readFileSync(file, 'utf8')
      const told = new Set<string>()
      for (const [id, why] of [
        ['nothing', /is not known to this guard/u],
        ['waits', /has not failed, it is waiting/u],
        ['done', /did not fail/u],
        ['erased', /was erased and holds no input/u],
        ['kept', /was captured before, in evals\/note-desk\/run-kept\.yaml/u],
        ['other', /has no agent nobody/u],
        ['wide', /gives no valid case/u],
        ['bare', /came without the input schema of its plan/u],
        ['locked', /answered 403.*This key may not read it/u],
      ] as const) {
        const { code, io } = await capture(id)
        assert.equal(code, 1, id)
        assert.match(io.errors.join('\n'), why)
        told.add(io.errors.join('\n'))
      }
      assert.equal(told.size, 9)
      assert.equal(readFileSync(file, 'utf8'), before)
      assert.deepEqual(readdirSync(join(root, `evals/${AGENT}`)), ['run-kept.yaml'])
    })
    const alone = keep(root)
    assert.equal(await main(['eval:capture', 'R1', '--url', 'http://127.0.0.1:1'], alone), 1)
    assert.match(
      alone.errors.join('\n'),
      /nothing answers at http:\/\/127\.0\.0\.1:1, so no case was written.*Start that guard/u,
    )
    for (const args of [['a b'], [], ['a', '--url', 'x'], ['a', '--nope'], ['a', 'b']]) {
      const io = keep(root)
      assert.equal(await main(['eval:capture', ...args], io), 1)
      assert.match(io.errors.join('\n'), /Run baori eval:capture <run id>/u)
    }
  }))

void test('AC-130: a run that failed on the real guard is captured, and its case runs on the guard', () =>
  withAgent(async (root) => {
    const step = 'app/steps/StartNoteDesk.ts'
    const text = readFileSync(join(root, step), 'utf8')
    put(
      root,
      step,
      text.replace('return {', "if (text.startsWith('stop')) throw new Error('no')\n    return {"),
    )
    const built = await buildProject(root)
    const { plans } = built
    const scratch = join(root, 'storage')
    put(root, 'storage/entries.json', testEntries(built))
    const worker = await startWorker({ root, plans, port: 0 })
    const guard = await startGuardProcess({
      binary: await buildGuard({ scratch }),
      port: 0,
      plans: join(root, plansFolder),
      ...guardFiles(root),
      entries: join(scratch, 'entries.json'),
      worker: worker.url,
      onLog: () => undefined,
    })
    try {
      const started = await fetch(`${guard.url}/api/runs`, {
        method: 'POST',
        headers: { ...devBearer, 'content-type': 'application/json' },
        body: JSON.stringify({ agent: AGENT, input: { text: 'stop, mail a@b.example' } }),
      })
      const said = await started.text()
      assert.equal(started.status, 202, said)
      const { runId } = JSON.parse(said) as { runId: string }
      const stream = await fetch(`${guard.url}/api/runs/${runId}/events`, { headers: devBearer })
      assert.match(await stream.text(), /RUN_ERROR/u)
      const io = keep(root)
      const captured = await main(['eval:capture', runId, '--url', guard.url], io)
      assert.equal(captured, 0, io.errors.join('\n'))
      const file = `evals/${AGENT}/run-${runId}.yaml`
      assert.match(readFileSync(join(root, file), 'utf8'), /text: stop, mail made up/u)
    } finally {
      await guard.stop()
      await worker.stop()
    }
    const io = keep(root)
    assert.equal(await main(['test', '--evals', '--agent', AGENT], io), 1)
    assert.match(io.lines.join('\n'), /FAIL run-.*\nFakes answer for the models here/su)
    const measured = keep(root)
    assert.equal(await main([...live, '--agent', AGENT], measured), 1, measured.errors.join('\n'))
    assert.match(measured.lines.join('\n'), /passed 0 of 3 tries\.[^]*A run cost 0/u)
  }))

void test('AC-130: a captured email fits its field again, and a field no made-up value fits is named', () =>
  withAgent(async (root) => {
    const personal = { type: 'string', dataClass: 'personal' }
    const vat = { ...personal, pattern: '^NL[0-9]{9}B[0-9]{2}$' }
    const properties = { email: { ...personal, format: 'email' }, vat }
    const run = {
      agent: AGENT,
      status: 'failed',
      input: { email: 'femke@visser.nl', vat: 'NL001234567B01' },
    }
    await withRuns(
      { R1: { run, plan: { input: { type: 'object', properties } } } },
      async (url) => {
        const io = keep(root)
        assert.equal(await main(['eval:capture', 'R1', '--url', url], io), 0, io.errors.join('\n'))
        const text = readFileSync(join(root, `evals/${AGENT}/run-R1.yaml`), 'utf8')
        assert.match(text, /email: made\.up@example\.com\n {2}vat: made up/u)
        assert.match(
          io.lines.join('\n'),
          /4\. No made-up value fits these fields\. Fill them in: \/vat must match pattern/u,
        )
      },
    )
  }))
