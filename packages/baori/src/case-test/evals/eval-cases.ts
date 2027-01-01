/** The eval cases of an agent: every .yaml file of its case folder, each in the form of a case file. */
import { readdir, readFile } from 'node:fs/promises'
import { join, normalize, posix } from 'node:path'

import { checkCaseFile, type AgentManifest, type CaseFile } from '@baori/contract'

import { safeCaseYaml } from '../../case/safe-yaml.js'
import { evalCaseBroken, evalFolderOutside } from '../../errors/make/evals.js'

/** One eval case, named after its file. */
export interface EvalCase {
  readonly name: string
  readonly input: CaseFile['input']
  readonly expected: CaseFile['expected']
}

/** What a person need not write in an eval case: the stamps of a saved case. */
const stamps = {
  schema_version: '1.0.0',
  doc_type: 'baori.case',
  id: 'C-00000000000000000000000000',
  scrub: {
    scanned_at: '1970-01-01T00:00:00Z',
    scanner: 'none',
    scanner_version: '1.0.0',
    replaced: [],
  },
  created_at: '1970-01-01T00:00:00Z',
}

/** The case folder of an agent, relative to the project: evals.cases of agent.yaml, else evals/<agent>. */
export function evalFolderOf(agent: string, manifest: Pick<AgentManifest, 'evals'>): string {
  const declared = manifest.evals?.cases
  if (declared === undefined) return `evals/${agent}`
  const folder = posix.normalize(declared).replace(/\/$/u, '')
  if (
    folder === '.' ||
    folder.startsWith('..') ||
    posix.isAbsolute(folder) ||
    folder.includes('\\')
  )
    throw evalFolderOutside(agent, declared)
  return folder
}

const namesIn = async (folder: string): Promise<string[]> => {
  try {
    return (await readdir(folder)).filter((name) => name.endsWith('.yaml')).sort()
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return []
    throw error
  }
}

function caseOf(file: string, agent: string, text: string): CaseFile {
  const read = (): unknown => {
    try {
      return safeCaseYaml(text)
    } catch (error) {
      throw evalCaseBroken(file, error instanceof Error ? error.message : 'it is not YAML.')
    }
  }
  const checked = checkCaseFile({ ...stamps, ...(read() as object) })
  if (!checked.ok) {
    const [first] = checked.problems
    throw evalCaseBroken(file, `${first?.path ?? ''} ${first?.message ?? ''}.`.trim())
  }
  if (checked.value.agent !== agent)
    throw evalCaseBroken(file, `it is a case of ${checked.value.agent}, not of ${agent}.`)
  return checked.value
}

/** Reads the eval cases of an agent, in the order of their names; an agent with no folder has none. */
export async function evalCasesOf(
  root: string,
  agent: string,
  manifest: Pick<AgentManifest, 'evals'>,
): Promise<readonly EvalCase[]> {
  const folder = evalFolderOf(agent, manifest)
  const cases: EvalCase[] = []
  for (const name of await namesIn(join(root, normalize(folder)))) {
    const file = posix.join(folder, name)
    const { input, expected } = caseOf(file, agent, await readFile(join(root, file), 'utf8'))
    cases.push({ name: name.slice(0, -'.yaml'.length), input, expected })
  }
  return cases
}
