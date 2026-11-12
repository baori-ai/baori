import { fakeAfterWorkerStart, fakeFunctionFromTest, fakeNamelessClass } from '../errors/worker.js'
import { clearReports } from './reports.js'

/** What a fake replaces. */
export type FakeKind = 'ai' | 'tool' | 'agent' | 'memory' | 'knowledge'

/** A registered answer: a value, a function of the input, or undefined for found nothing. */
export interface RegisteredFake {
  readonly answer: unknown
}

/** One fake as it crosses to the worker. An entry with no value answers undefined. */
export interface FakeEntry {
  readonly kind: FakeKind
  readonly name: string
  readonly value?: unknown
}

const spoken: Readonly<Record<FakeKind, string>> = {
  ai: 'AI',
  tool: 'Tool',
  agent: 'Agent',
  memory: 'Memory',
  knowledge: 'Knowledge',
}
const fakes = new Map<string, RegisteredFake & { readonly kind: FakeKind; readonly name: string }>()
let workers = 0

const keyOf = (kind: FakeKind, name: string): string => `${kind}:${name}`

function refuseWhileRunning(): void {
  if (workers > 0) throw fakeAfterWorkerStart()
}

/** Registers a fake by the class's name; a later registration wins. */
export function registerFake(
  kind: FakeKind,
  cls: { readonly name: string },
  answer: unknown,
): void {
  refuseWhileRunning()
  if (cls.name === '') throw fakeNamelessClass(spoken[kind])
  fakes.set(keyOf(kind, cls.name), { kind, name: cls.name, answer })
}

/** Clears every fake and every report a run made, between tests. */
export function resetFakes(): void {
  refuseWhileRunning()
  fakes.clear()
  clearReports()
}

/** The fake of one class, if it has one. */
export function fakeOf(kind: FakeKind, name: string): RegisteredFake | undefined {
  return fakes.get(keyOf(kind, name))
}

/** The fake's answer to an input: its value, or what its function gives. */
export function answerOf(fake: RegisteredFake, input: unknown): unknown {
  return typeof fake.answer === 'function'
    ? (fake.answer as (input: unknown) => unknown)(input)
    : fake.answer
}

/** Every fake as data, refusing a function, which cannot cross to the worker. */
export function fakeSnapshot(): FakeEntry[] {
  return [...fakes.values()].map(({ kind, name, answer }) => {
    if (typeof answer === 'function') throw fakeFunctionFromTest(spoken[kind], name)
    return answer === undefined ? { kind, name } : { kind, name, value: answer }
  })
}

/** Lays a snapshot over what the project's own fake files registered. */
export function applyFakes(entries: readonly FakeEntry[]): void {
  for (const { kind, name, value } of entries)
    fakes.set(keyOf(kind, name), { kind, name, answer: value })
}

/** Marks a worker as running in this process, so its fakes hold still. */
export function workerStarted(): void {
  workers += 1
}

export function workerStopped(): void {
  workers -= 1
}
