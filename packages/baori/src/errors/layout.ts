import { BuildError } from './BuildError.js'

/** Names the root by its folder name, as a sentence carries no absolute path. */
export function noAppFolder(root: string): BuildError {
  return new BuildError(
    'no-app-folder',
    `There is no app/ folder in ${root}. Baori compiles an application from app/. Create app/ ` +
      'and move agents/ and tools/ under it, or compile from the project root.',
  )
}

export function toolClash(key: string, files: readonly string[]): BuildError {
  const [first, second] = [...files].sort()
  return new BuildError(
    'tool-clash',
    `Two tools are named ${key}: ${String(first)} and ${String(second)}. Tool names are unique ` +
      'across the application. Rename one class and its file together, then update agent.yaml ' +
      'and connections in baori.config.ts.',
  )
}

export function agentClash(name: string, files: readonly string[]): BuildError {
  const [first, second] = [...files].sort()
  return new BuildError(
    'agent-clash',
    `Two agents are named ${name}: ${String(first)} and ${String(second)}. Agent names are ` +
      "unique across the application. Rename one agent's folder and its class file together.",
  )
}

export function misplacedAgent(file: string): BuildError {
  return new BuildError(
    'misplaced-agent',
    `${file} is not where Baori reads an agent. Move the agent folder to app/agents/<name>/ or ` +
      'app/<module>/agents/<name>/.',
  )
}

export function misplacedFakes(file: string): BuildError {
  return new BuildError(
    'misplaced-fakes',
    `${file} is not where Baori reads a fake. Fakes are shared across modules: move it to app/fakes/.`,
  )
}

export function reservedModule(file: string, folder: string): BuildError {
  return new BuildError(
    'reserved-module',
    `${file} sits in app/${folder}/, but ${folder} is reserved for code shared across modules. ` +
      'Pick another module name for it.',
  )
}

/** The class file an agent lacks, and whether its folder still holds the old entry file. */
export interface MissingClassFile {
  readonly agent: string
  readonly file: string
  readonly cls: string
  readonly leftover: boolean
}

export function missingClassFile(missing: MissingClassFile): BuildError {
  const rename = missing.leftover ? ` Rename agent.ts to ${missing.cls}.ts.` : ''
  return new BuildError(
    'missing-class-file',
    `The agent ${missing.agent} has no class file ${missing.file}. Add it, named exactly like ` +
      `this.${rename}`,
  )
}
