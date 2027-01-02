/**
 * How CI deals the long checks: the functions of scripts/checks/shard.mjs with their types, the slices of each check
 * and everything each check runs.
 */
import { execFileSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { join } from 'node:path'

const root = join(import.meta.dirname, '..', '..')

export interface Shard {
  index: number
  total: number
}
export interface Weights {
  setUp: number
  lanes: number
  alone?: string[]
  longestFirst?: boolean
  other: number
  seconds: Record<string, number>
  longTests?: Record<string, number>
}
export const numbered = (total: number): string[] =>
  Array.from({ length: total }, (_, at) => `${String(at + 1)}/${String(total)}`)
export const { plannedSeconds, shardOf, sliceOf, weightsOf } = (await import(
  new URL('../../scripts/checks/shard.mjs', import.meta.url).href
)) as {
  plannedSeconds: (items: readonly string[], weights: Weights) => number
  shardOf: (env: Record<string, string>) => Shard | undefined
  sliceOf: (items: readonly string[], shard: Shard | undefined, weights?: Weights) => string[]
  weightsOf: (check: string) => Weights
}
const rounds = (await import(
  new URL('../../scripts/dockerproofs-rounds.mjs', import.meta.url).href
)) as {
  packagesBut: (options: { cwd: string }) => string[]
  partArgs: (
    item: string,
    given: { flags: string[]; options: object; list: () => { status: number; stdout: string } },
  ) => string[]
  PARTS: Record<string, number>
  restItems: (packages: readonly string[]) => string[]
}
export const { partArgs, PARTS, restItems } = rounds
/** How many slices CI deals each check to. */
export const SLICES = {
  tooling: 12,
  framework: 4,
  view: 3,
  'go-race': 3,
  dockerproofs: 10,
} as const
/** The most a job is planned to take, its set-up included, so a slow runner still ends within eight minutes. */
export const PLANNED_SECONDS = 390

const goPackages = (tags: readonly string[]): string[] =>
  execFileSync('go', ['list', ...tags, './...'], { cwd: join(root, 'runtime'), encoding: 'utf8' })
    .split('\n')
    .filter((line) => line !== '')

export const testsIn = (folder: string): string[] =>
  readdirSync(join(root, folder))
    .filter((name) => /\.test\.tsx?$/u.test(name) && !name.includes('-firefox.test.'))
    .map((name) => `test/${name}`)

/** Everything each check really runs. */
export const allItems = (): Record<keyof typeof SLICES, string[]> => ({
  tooling: testsIn('test'),
  framework: testsIn('packages/baori/test'),
  view: testsIn('packages/view/test'),
  'go-race': goPackages([]),
  dockerproofs: restItems(rounds.packagesBut({ cwd: join(root, 'runtime') })),
})

/** The slices of a check, and the seconds each of its jobs is planned to take with its set-up. */
export const planOf = (
  items: readonly string[],
  total: number,
  weights: Weights,
): readonly { value: string; slice: string[]; planned: number }[] =>
  numbered(total).map((value) => {
    const slice = sliceOf(items, shardOf({ BAORI_SHARD: value }), weights)
    return { value, slice, planned: weights.setUp + plannedSeconds(slice, weights) }
  })
