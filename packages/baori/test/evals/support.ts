import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { dirname, join } from 'node:path'

import { judgeEvals } from '../../src/case-test/evals/gate-evals.js'
import { localGateOf } from '../../src/case-test/local-gate.js'
import type { CaseRun, Observed } from '../../src/case-test/run-case.js'
import { buildProject } from '../../src/cli/build/build-project.js'
import { main } from '../../src/cli/main.js'
import type { EvalVerdict } from '../../src/case-test/evals/score.js'
import type { GateResult } from '../../src/seams/release.js'
import { keep, type Kept } from '../cli-support.js'
import { inCreated, pointAtSource } from '../make/project.js'

export const AGENT = 'note-desk'
const manifest = `app/agents/${AGENT}/agent.yaml`

export const put = (root: string, file: string, text: string): void => {
  mkdirSync(dirname(join(root, file)), { recursive: true })
  writeFileSync(join(root, file), text)
}

/** Changes agent.yaml of the agent under test. */
export const manifestWith = (root: string, change: (text: string) => string): void => {
  put(root, manifest, change(readFileSync(join(root, manifest), 'utf8')))
}

/** An eval case the agent finishes. */
export const caseText = (text: string): string =>
  `agent: ${AGENT}\nsummary: A note.\ninput: { text: ${text} }\nexpected: { outcome: It is tidy. }\n`

/** Runs a body in a created project that holds one agent whose first step tidies a text. */
export const withAgent = <T>(body: (root: string) => Promise<T>): Promise<T> =>
  inCreated(async (root) => {
    const io = keep(root)
    if ((await main(['make:agent', 'NoteDesk'], io)) !== 0) throw new Error(io.errors.join('\n'))
    pointAtSource(root)
    return body(root)
  })

/** The ending of one run, as a test wants it. */
export const ended = (passed: boolean, amount?: number): Observed => ({
  finished: passed,
  paused: false,
  refused: !passed,
  ...(amount === undefined ? {} : { cost: { amount, currency: 'EUR' } }),
})

const noGuard = (): Promise<string> => Promise.reject(new Error('the guard must not be built'))

/** Runs a command, its evals answered by the given runner instead of the guard. */
export const command = (
  root: string,
  args: readonly string[],
  runCase: (run: CaseRun) => Observed,
): Promise<Ran> => answered({ root, args }, runCase)

type Ran = Kept & { readonly code: number }

/** The same with a person at the terminal, who answers the one question. */
export async function answered(
  { root, args, answer }: { root: string; args: readonly string[]; answer?: boolean | undefined },
  runCase: (run: CaseRun) => Observed,
): Promise<Ran> {
  const io = keep(root)
  const code = await main(args, io, {
    buildGuard: noGuard,
    terminal: () => (answer === undefined ? undefined : () => Promise.resolve(answer)),
    evals: { built: () => buildProject(root), runCase: (run) => Promise.resolve(runCase(run)) },
  })
  return { ...io, code }
}

/** What the gate says of the agent under test, beside the agent the project was created with. */
export const ofAgent = ({ evals = [] }: GateResult): EvalVerdict | undefined =>
  evals.find(({ agent }) => agent === AGENT)

/** Runs the local gate with no frozen case, its evals judged on the real build. */
export const gate = (root: string): Promise<GateResult> =>
  localGateOf({
    checks: () => Promise.resolve({ passed: 1, failed: 0 }),
    clock: () => new Date('2026-12-30T10:00:00Z'),
    runCase: () => Promise.resolve(ended(true)),
    runAttack: () => Promise.resolve('refused'),
    evals: async () => judgeEvals(await buildProject(root)),
  })(root)

/** A guard that knows the given runs, by id, for as long as the body runs. */
export async function withRuns<T>(
  runs: Readonly<Record<string, unknown>>,
  body: (url: string) => Promise<T>,
): Promise<T> {
  const server = createServer((request, response) => {
    const run = runs[(request.url ?? '').replace('/api/runs/', '')]
    const status = run === undefined ? 404 : run === 'locked' ? 403 : 200
    response.writeHead(status, { 'content-type': 'application/json' })
    response.end(JSON.stringify(status === 200 ? run : { error: 'This key may not read it.' }))
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const address = server.address()
  const port = typeof address === 'object' && address !== null ? address.port : 0
  try {
    return await body(`http://127.0.0.1:${String(port)}`)
  } finally {
    server.close()
  }
}
