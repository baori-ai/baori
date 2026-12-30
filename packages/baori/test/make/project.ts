import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

import { ESLint } from 'eslint'
import ts from 'typescript'

import type { DraftDescription } from '@baori/contract'

import { appFiles } from '../../src/create/app-files.js'
import { within } from '../config-support.js'
import { draft } from '../create/create-support.js'

const repo = fileURLToPath(new URL('../../../../', import.meta.url))
const source = fileURLToPath(new URL('../../src/index.ts', import.meta.url))

/** Runs a body in the app folder of a project as baori create writes it, with no outside connection. */
export const inCreated = <T>(body: (root: string) => Promise<T>): Promise<T> => {
  const files = appFiles({ ...draft, connections: [] } as unknown as DraftDescription)
  return within(
    Object.fromEntries(files.map(({ path, text }) => [path.replace(/^agents\//u, ''), text])),
    body,
  )
}

/** Every file under a folder, relative to it and sorted. */
export const filesOf = (root: string): string[] =>
  readdirSync(root, { recursive: true, withFileTypes: true })
    .filter((entry) => !entry.isDirectory())
    .map((entry) => relative(root, join(entry.parentPath, entry.name)))
    .sort()

/** Points each import of baori at the source, as a build in this repository reads one copy of its classes. */
export function pointAtSource(root: string): void {
  for (const file of filesOf(root).filter((name) => /\.(?:ts|js)$/u.test(name))) {
    const path = join(root, file)
    const to = relative(join(path, '..'), source).replace(/\.ts$/u, '.js')
    writeFileSync(path, readFileSync(path, 'utf8').replaceAll("from 'baori'", `from '${to}'`))
  }
}

/** What the strict compiler says about the TypeScript files of a project, read against the starter settings. */
export function typeProblems(root: string): string[] {
  const starter = join(repo, 'packages/baori/tsconfig.starter.json')
  const { config } = ts.readConfigFile(starter, (path) => readFileSync(path, 'utf8')) as {
    config: { compilerOptions: unknown }
  }
  const { options } = ts.convertCompilerOptionsFromJson(config.compilerOptions, root)
  const files = filesOf(root).filter((name) => name.endsWith('.ts'))
  const program = ts.createProgram(
    files.map((name) => join(root, name)),
    { ...options, noEmit: true },
  )
  return files
    .flatMap((name) => [
      ...ts.getPreEmitDiagnostics(program, program.getSourceFile(join(root, name))),
    ])
    .map(
      ({ messageText, file }) =>
        `${file?.fileName ?? ''}: ${ts.flattenDiagnosticMessageText(messageText, ' ')}`,
    )
}

/** What the linter of this repository, with its typed rules, says about the given files of a project. */
export async function lintProblems(root: string, files: readonly string[]): Promise<string[]> {
  const eslint = new ESLint({
    cwd: repo,
    ignore: false,
    overrideConfig: [
      { languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: root } } },
      { files: ['**/*.js'], languageOptions: { parserOptions: { projectService: false } } },
    ],
  })
  const results = await eslint.lintFiles(files.map((file) => join(root, file)))
  return results.flatMap(({ filePath, messages }) =>
    messages.map(
      ({ ruleId, message }) => `${relative(root, filePath)}: ${ruleId ?? ''} ${message}`,
    ),
  )
}
