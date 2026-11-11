import { randomUUID } from 'node:crypto'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import { checkValue, explain, type ConnectorTool } from '@baori/contract'

import { exampleOf } from '../connectors/openapi/example.js'
import { toolsOfPackage } from '../connectors/package/package-tools.js'
import { finding, rules, type Checked, type Finding } from './checks-shape.js'

type Fake = (input: unknown) => unknown

interface Markers {
  readonly byKey: ReadonlyMap<string, string>
  readonly restore: () => void
}

function setMarkers(keys: readonly string[]): Markers {
  const before = keys.map((key) => [key, process.env[key]] as const)
  const byKey = new Map(keys.map((key) => [key, `suite-marker-${randomUUID()}`]))
  for (const [key, marker] of byKey) process.env[key] = marker
  const restore = (): void => {
    for (const [key, value] of before) {
      if (value === undefined) Reflect.deleteProperty(process.env, key)
      else process.env[key] = value
    }
  }
  return { byKey, restore }
}

function captured(stream: NodeJS.WriteStream, keep: (chunk: unknown) => boolean): () => void {
  const own = Object.getOwnPropertyDescriptor(stream, 'write')
  Object.defineProperty(stream, 'write', { value: keep, configurable: true, writable: true })
  return () => {
    Reflect.deleteProperty(stream, 'write')
    Object.defineProperties(stream, own === undefined ? {} : { write: own })
  }
}

/** Runs a body with everything it prints kept and not shown, and gives what was printed. */
async function printedBy(body: () => Promise<void>): Promise<string> {
  let printed = ''
  const keep = (chunk: unknown): boolean => {
    printed += String(chunk)
    return true
  }
  const restores = [process.stdout, process.stderr].map((stream) => captured(stream, keep))
  try {
    await body()
  } finally {
    for (const restore of restores) restore()
  }
  return printed
}

interface Call {
  readonly output?: unknown
  readonly thrown?: string
}

async function called(fake: Fake, input: unknown): Promise<Call> {
  try {
    return { output: await fake(input) }
  } catch (error) {
    return {
      thrown: error instanceof Error ? `${error.message}\n${String(error.stack)}` : String(error),
    }
  }
}

const shown = (call: Call): string => `${JSON.stringify(call.output)}\n${call.thrown ?? ''}`

async function toolFindings(
  about: { name: string; tool: string },
  made: ConnectorTool,
  fake: unknown,
): Promise<{ findings: Finding[]; text: string }> {
  if (typeof fake !== 'function') {
    const why = 'the fake has no function of that name. Add one to its default export.'
    return { findings: [finding(rules.fake, about, why)], text: '' }
  }
  const run = fake as Fake
  const calls: Call[] = []
  const printed = await printedBy(async () => {
    calls.push(await called(run, exampleOf(made.input)), await called(run, {}))
    calls.push(await called(run, undefined))
  })
  const first = calls[0] ?? {}
  const text = `${calls.map(shown).join('\n')}\n${printed}`
  if (first.thrown !== undefined) {
    const why = 'the fake threw on an input its schema accepts. It must answer.'
    return { findings: [finding(rules.fake, about, why)], text }
  }
  const valid = checkValue(made.output, first.output)
  if (valid.ok) return { findings: [], text }
  const why = `the fake answered with a value its output schema refuses: ${explain(valid.problems)}.`
  return { findings: [finding(rules.fake, about, why)], text }
}

function leaks(about: { name: string; tool: string }, text: string, markers: Markers): Finding[] {
  return [...markers.byKey]
    .filter(([, marker]) => text.includes(marker))
    .map(([key]) =>
      finding(
        rules.secret,
        about,
        `the value of ${key} was found in what the fake answered, threw or printed. A fake ` +
          'never reads a key.',
      ),
    )
}

let runs = 0

/**
 * The checks that run the fake: with a marker set for every env key the package declares, each
 * tool is called with an input its schema accepts, which must give an answer its output schema
 * accepts, and then with inputs it may refuse. A marker in an answer, an error or a printed line
 * is a secret in output.
 */
export async function fakeFindings(pack: Checked): Promise<Finding[]> {
  const markers = setMarkers(pack.block.env)
  try {
    runs += 1
    const file = `${pathToFileURL(join(pack.folder, pack.block.fake)).href}?suite=${String(runs)}`
    const loaded = (await import(file)) as { default?: Record<string, unknown> }
    const found: Finding[] = []
    for (const [grant, made] of toolsOfPackage(pack.block.driver, pack)) {
      const tool = grant.slice(pack.block.driver.length + 1)
      const about = { name: pack.name, tool }
      const { findings, text } = await toolFindings(about, made, loaded.default?.[tool])
      found.push(...findings, ...leaks(about, text, markers))
    }
    return found
  } finally {
    markers.restore()
  }
}
