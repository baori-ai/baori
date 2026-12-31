// Keeps every package README true for the released version: a published package is never called private, no README
// names a version after the released line, one that was never released or a retired model, and none says a connector plays on fakes only when the
// guard calls it live. The README make:connector writes is held to the same rules.
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { connectorFiles } from '../packages/baori/src/cli/make/connector-files.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(root, file), 'utf8')

interface Manifest {
  readonly name: string
  readonly version: string
  readonly private?: boolean
  readonly baori?: { readonly tools?: object }
}

interface Readme {
  readonly file: string
  readonly text: string
  readonly name: string
  readonly liveTools: boolean
}

const manifestOf = (folder: string): Manifest =>
  JSON.parse(read(`packages/${folder}/package.json`)) as Manifest

/** The version every package of a release carries, which is the version npm shows. */
const RELEASED = manifestOf('baori').version

/** The version the changelog says was prepared and never released. */
const NEVER_RELEASED = /(?<![\d.])0\.1\.2(?![\d.]*\d)/u

/** The model ids the packages' own pages record as retired by their vendor. */
const RETIRED_MODELS = ['mistral-small-2506', 'mistral-medium-2505', 'mistral-large-2411']

const published = (): Readme[] =>
  readdirSync(join(root, 'packages'))
    .filter((folder) => existsSync(join(root, 'packages', folder, 'package.json')))
    .map((folder) => ({ folder, manifest: manifestOf(folder) }))
    .filter(({ manifest }) => manifest.private !== true)
    .map(({ folder, manifest }) => ({
      file: `packages/${folder}/README.md`,
      text: read(`packages/${folder}/README.md`),
      name: manifest.name,
      liveTools: folder.startsWith('connector-') && manifest.baori?.tools !== undefined,
    }))

const made = (): Readme => ({
  file: 'the README of make:connector',
  text: connectorFiles({ driver: 'acme', name: '@acme/baori-connector-acme' })['README.md'] ?? '',
  name: '@acme/baori-connector-acme',
  liveTools: true,
})

const numbers = (version: string): number[] => version.split('.').map(Number)
const after = (one: string, other: string): boolean => {
  const [left, right] = [numbers(one), numbers(other)]
  const at = [0, 1, 2].find((place) => (left[place] ?? 0) !== (right[place] ?? 0)) ?? 0
  return (left[at] ?? 0) > (right[at] ?? 0)
}

/** The versions of the released line a README names, as "since 0.2" or "@baori/x@0.2.0". */
const versionsIn = (text: string): string[] =>
  [
    ...text.matchAll(
      /(?:\b(?:since|from|until|version|release)\s+v?|@baori\/[\w-]+@)(0\.\d+(?:\.\d+)?)/giu,
    ),
  ].map((found) => found[1] ?? '')

const retiredIn = (text: string): string[] =>
  text
    .split('\n')
    .filter((line) => !/\bretired\b/u.test(line))
    .flatMap((line) => RETIRED_MODELS.filter((model) => line.includes(model)))

/** What a README says that is not true of the released package. */
function problems({ file, text, name, liveTools }: Readme): string[] {
  const found: string[] = []
  if (/private (?:to this repository )?for now|private to this repository/iu.test(text))
    found.push(`${file} calls a published package private`)
  if (/^npm install$/mu.test(text) && !/npm install (?:--global )?@?[a-z]/u.test(text))
    found.push(`${file} never says how to install ${name}`)
  for (const version of versionsIn(text).filter((one) => after(one, RELEASED)))
    found.push(`${file} names version ${version}, after the released ${RELEASED}`)
  if (NEVER_RELEASED.test(text)) found.push(`${file} names 0.1.2, which was never released`)
  for (const model of retiredIn(text)) found.push(`${file} names the retired model ${model}`)
  if (liveTools && /plays? on fakes only|Real calls [^.]*come in the next change/iu.test(text))
    found.push(`${file} says fakes only, and the guard calls it live`)
  return found
}

// @obligation AC-3
void test('AC-3: every published package README and the one make:connector writes are true for the released version', () => {
  const readmes = published()
  assert.ok(readmes.length >= 40, `only ${String(readmes.length)} published packages were found`)
  assert.deepEqual([...readmes, made()].flatMap(problems), [])
})

// @obligation AC-3
void test('AC-3: a false README fails by file name, once for each false line', () => {
  const file = 'packages/connector-acme/README.md'
  const text = [
    'It is a workspace of this repository and private for now.',
    'npm install',
    'Since 9.9 it does more.',
    'From 0.1.2 on, npm has it.',
    "cheap: [{ model: 'compatible:mistral-small-2506' }]",
    'For now its tools play on fakes only.',
  ].join('\n')
  const found = problems({
    file,
    text: text.replace('9.9', '0.99'),
    name: '@baori/connector-acme',
    liveTools: true,
  })
  assert.equal(found.length, 6, found.join('\n'))
  for (const one of found) assert.ok(one.startsWith(file), one)
})

// @obligation AC-3
void test('AC-3: the connector guides call no published package private', () => {
  for (const guide of ['README.md', 'authoring.md'])
    assert.doesNotMatch(
      read(`docs/instructions/connectors/${guide}`),
      /private to this repository/u,
      guide,
    )
})
