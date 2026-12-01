import type { ModelArtifact } from '../cli/build/image/model-weights.js'
import { BuildError } from './BuildError.js'

const commands =
  'Run baori create, baori build, baori dev, baori doctor, baori explain, baori story, baori entries:list, ' +
  'baori connections:accept, baori connections:record, baori make:connector, baori make:memory, ' +
  'baori make:knowledge, baori knowledge:sync, baori key:create, ' +
  'baori key:list, baori key:revoke, baori subject:show, baori subject:erase, baori subject:correct, baori erase, baori release, ' +
  'baori rollback, baori deploy, baori band, baori preview, baori receipt, baori risk, baori trust-card, ' +
  'baori leave or baori test --scale.'

export function badCommand(given: string | undefined): BuildError {
  const opening =
    given === undefined ? 'baori needs a command.' : `${given} is not a baori command.`
  return new BuildError('bad-command', `${opening} ${commands}`)
}

/** A flag the command does not take, or one with no value, with what the command does take. */
export function badFlag(what: string, usage: string): BuildError {
  return new BuildError('bad-flag', `${what}. Run ${usage}.`)
}

export function badPort(given: string): BuildError {
  return new BuildError(
    'bad-port',
    `--port takes a port number from 0 to 65535, and ${given} is not one. Pass a number, or 0 for a free port.`,
  )
}

export function noAgents(root: string): BuildError {
  return new BuildError(
    'no-agents',
    `There is no agent under app/ in ${root}. Add app/agents/<name>/agent.yaml and its class file, then try again.`,
  )
}

export function plansFolderLink(folder: string): BuildError {
  return new BuildError(
    'plans-folder-link',
    `${folder} is a symbolic link, and Baori writes plans only into a real folder of this project. Remove the link and build again.`,
  )
}

export function badSamples(file: string, why: string): BuildError {
  return new BuildError(
    'bad-samples',
    `${file} ${why}. Make it a JSON array holding at least one input, or remove the file.`,
  )
}

export function goMissing(): BuildError {
  return new BuildError(
    'go-missing',
    'baori dev builds the guard with the Go toolchain, and go is not on your PATH. Install Go, then run baori dev again.',
  )
}

export function runtimeMissing(): BuildError {
  return new BuildError(
    'runtime-missing',
    'baori dev builds the guard from the runtime folder of the Baori repository, and that folder is not beside this package. Run baori dev from a clone of the repository.',
  )
}

export function guardStopped(said: string): BuildError {
  return new BuildError(
    'guard-stopped',
    `The guard stopped before it was serving: ${said}. Fix that, then run baori dev again.`,
  )
}

export function devPartDied(part: string, how: string): BuildError {
  return new BuildError(
    'dev-part-died',
    `The ${part} stopped on its own (${how}), so baori dev stopped too. Read its last lines above, then run baori dev again.`,
  )
}

export function rebuildKept(why: string): BuildError {
  return new BuildError(
    'rebuild-kept',
    `The rebuild did not land, so the old plans and worker stay: ${why}. Fix that, then run baori build again.`,
  )
}

export function explainNoPlan(agent: string): BuildError {
  return new BuildError(
    'explain-no-plan',
    `There is no built plan for ${agent}. Run baori build first, then baori explain ${agent}.`,
  )
}

export function explainUnknownAgent(agent: string, known: readonly string[]): BuildError {
  return new BuildError(
    'explain-unknown-agent',
    `There is no built plan for ${agent}. The built agents are ${known.join(', ')}. If it is new, run baori build.`,
  )
}

export function explainBadPlan(file: string): BuildError {
  return new BuildError(
    'explain-bad-plan',
    `${file} is not a plan baori explain can read. Run baori build to write it again.`,
  )
}

export function storyNoGuard(url: string): BuildError {
  return new BuildError(
    'story-no-guard',
    `Nothing answers at ${url}. Start baori dev, then pass the View link it prints to --url.`,
  )
}

export function storyNotFakes(mode: string): BuildError {
  return new BuildError(
    'story-not-fakes',
    `This guard runs in ${mode} mode. A story file holds a run's data as it is, so baori story saves only runs on fakes.`,
  )
}

export function storyUnknownRun(run: string): BuildError {
  return new BuildError(
    'story-unknown-run',
    `The guard has no run ${run}. Runs live in its memory, so name one from this baori dev's run list.`,
  )
}

export function storyRunOpen(run: string, state: string): BuildError {
  return new BuildError(
    'story-run-open',
    `Run ${run} is ${state}, not ended. Save its story once it has finished.`,
  )
}

export function storyNoTemplate(): BuildError {
  return new BuildError(
    'story-no-template',
    'The living view is not built, so there is no story template. Run npm run build, then baori story again.',
  )
}

/** An image whose context bundles model weights or a model server, named one by one (B30). */
export function modelBundled(finds: readonly ModelArtifact[]): BuildError {
  const list = finds.map((find) => `${find.path} (${find.detail})`).join('; ')
  return new BuildError(
    'model-bundled',
    `This image bundles a model, and Baori reaches models as connections, never bundled (B30). Found: ${list}. Remove them, or reach the model as a connection, then build with --image again.`,
  )
}

/** An image whose signature does not check out against the expected key: a wrong key or a tamper. */
export function imageUnsigned(tag: string): BuildError {
  return new BuildError(
    'image-unsigned',
    `${tag} is not signed with that key, so it is refused. A wrong key or a changed image fails this check. Sign it with the customer's key, then verify again.`,
  )
}

/** A build flag that must be a positive number, with what was given. */
export function badNumberFlag(flag: string, given: string): BuildError {
  return new BuildError(
    'bad-number-flag',
    `${flag} takes a number, and ${given} is not one. Pass a size in MB, such as ${flag} 500.`,
  )
}
