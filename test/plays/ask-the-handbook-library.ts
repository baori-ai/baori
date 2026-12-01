import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { bin, type Dev } from '../cli-harness.js'
import { type ExampleCopy } from '../connectors/example-copies.js'
import { handbookCopy, apiOf } from './ask-the-handbook.js'

/** One file of the library the SharePoint fake lists: its name, its media type and its text. */
export interface LibraryFile {
  readonly name: string
  readonly mimeType: string
  readonly text: string
}

/** A library as the test holds it: files by item id; the version moves each time the test changes it. */
export type Library = Readonly<Record<string, LibraryFile>>

const markdown = 'text/markdown'
const word = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'

/** The leave policy of the play. */
export const leave: LibraryFile = {
  name: 'leave-policy.md',
  mimeType: markdown,
  text: '# Leave policy\n\n## Annual leave\n\nStaff get 25 days of paid leave a year, booked with their manager.\n',
}

/** The expenses policy of the play. */
export const expenses: LibraryFile = {
  name: 'expenses-policy.md',
  mimeType: markdown,
  text: '# Expenses policy\n\n## Claims\n\nClaim travel and meals within 30 days, with the receipt.\n',
}

/** A Word file and a PDF file, which sync counts as not read. */
export const unreadable: Library = {
  'item-rota': { name: 'rota.docx', mimeType: word, text: 'PK' },
  'item-contract': { name: 'supplier.pdf', mimeType: 'application/pdf', text: '%PDF-1.7' },
}

/** The library the play starts with. */
export const start: Library = { 'item-leave': leave, 'item-expenses': expenses }

/**
 * The project fake of the SharePoint tools: the library is read from library.json beside the app on
 * every call, so a test changes the library between two syncs. Written into a test copy only.
 */
function libraryFake(file: string): string {
  return [
    "import { readFileSync } from 'node:fs'",
    "import { tool } from 'baori'",
    "import { Tool } from 'baori/testing'",
    '',
    `const held = (): { version: number; files: Record<string, { name: string; mimeType: string; text: string; at: number }>; gone: Record<string, number> } =>`,
    `  JSON.parse(readFileSync(${JSON.stringify(file)}, 'utf8'))`,
    "const graph = 'https://graph.microsoft.com/v1.0/drives/drive-policies/root/delta'",
    '',
    "Tool.fake(tool('sharepoint/list-changes'), (input: { token?: string }) => {",
    '  const { version, files, gone } = held()',
    "  const since = Number(String(input.token ?? '0').replace(/^.*token=/u, '').replace(/^delta-/u, ''))",
    '  const value = [',
    '    ...Object.entries(files)',
    '      .filter(([, one]) => one.at > since)',
    '      .map(([id, one]) => ({ id, name: one.name, file: { mimeType: one.mimeType } })),',
    "    ...Object.entries(gone).filter(([, at]) => at > since).map(([id]) => ({ id, deleted: { state: 'deleted' } })),",
    '  ]',
    "  return { value, '@odata.deltaLink': `${graph}?token=delta-${String(version)}` }",
    '})',
    '',
    "Tool.fake(tool('sharepoint/download-file'), (input: { item_id: string }) => {",
    '  const one = held().files[input.item_id]',
    "  return { content: one?.text ?? '', mediaType: one?.mimeType ?? 'text/plain' }",
    '})',
    '',
  ].join('\n')
}

/** The same fake, but the library has been withdrawn from the app: every call is refused. */
function withdrawnFake(): string {
  return [
    "import { tool } from 'baori'",
    "import { Tool } from 'baori/testing'",
    '',
    'const refused = (): never => {',
    "  throw new Error('sharepoint: access to the library was withdrawn (403)')",
    '}',
    "Tool.fake(tool('sharepoint/list-changes'), refused)",
    "Tool.fake(tool('sharepoint/download-file'), refused)",
    '',
  ].join('\n')
}

/** What the library file holds: files with the version they last changed at, and ids removed at a version. */
function snapshot(version: number, library: Library, previous: Library): string {
  const files = Object.fromEntries(
    Object.entries(library).map(([id, one]) => [
      id,
      { ...one, at: previous[id]?.text === one.text ? 0 : version },
    ]),
  )
  const gone = Object.fromEntries(
    Object.keys(previous)
      .filter((id) => !(id in library))
      .map((id) => [id, version]),
  )
  return JSON.stringify({ version, files, gone })
}

/** A test copy whose SharePoint fake serves a library the test can change, or refuses every call. */
export interface LibraryCopy extends ExampleCopy {
  readonly change: (library: Library) => void
}

/**
 * A fresh copy of the example with its sample documents replaced by a SharePoint fake serving `first`.
 * `withdrawn` makes the fake refuse every call, as a library whose access was taken away does.
 */
export function libraryCopy(first: Library = start, withdrawn = false): LibraryCopy {
  const copy = handbookCopy()
  rmSync(join(copy.root, 'app', 'fakes', 'library.ts'))
  const file = join(copy.root, 'library.json')
  const fake = join(copy.root, 'app', 'fakes', 'sharepoint.ts')
  let version = 1
  let current = first
  writeFileSync(file, snapshot(version, first, {}).replaceAll('"at":0', '"at":1'))
  writeFileSync(fake, withdrawn ? withdrawnFake() : libraryFake(file))
  return {
    ...copy,
    change(library: Library): void {
      version += 1
      writeFileSync(file, snapshot(version, library, current))
      current = library
    },
  }
}

/** What a sync said: the exit status and every line it printed. */
export interface Synced {
  readonly status: number | null
  readonly text: string
}

/** Syncs the library into the handbook with the dev key, as a person runs baori knowledge:sync on fakes. */
export function syncNow(dev: Dev): Synced {
  const guard = apiOf(dev).replace(/\/api\/runs$/u, '')
  const run = spawnSync(process.execPath, [bin, 'knowledge:sync', 'handbook', '--url', guard], {
    cwd: dev.root,
    encoding: 'utf8',
  })
  assert.notEqual(run.status, null, run.stderr)
  return { status: run.status, text: `${run.stdout}\n${run.stderr}` }
}
