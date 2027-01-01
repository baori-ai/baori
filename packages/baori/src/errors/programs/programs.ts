import { BuildError } from '../BuildError.js'

/** The two ready programs a runtime package holds. */
export type Program = 'guard' | 'deploy'

/** What a sentence calls each program. */
const names: Readonly<Record<Program, string>> = {
  guard: 'guard',
  deploy: 'deploy program',
}

/** What the errors of an installed Baori name: the program, its runtime package and the version of baori. */
export interface ProgramAt {
  readonly program: Program
  readonly package: string
  readonly version: string
}

const reinstall = 'Delete node_modules and run npm install again, then run the command again.'

/** An install without the runtime package of this machine. */
export function programNotInstalled(at: ProgramAt): BuildError {
  return new BuildError(
    'guard-not-installed',
    `The ${names[at.program]} is not installed: baori ${at.version} needs the package ${at.package} on this machine, and it is not there. Run npm install --include=optional, then run the command again.`,
  )
}

/** A plugin, which never carries the programs, asked for something that needs one. */
export function programNotInPlugin(program: Program): BuildError {
  return new BuildError(
    'guard-not-installed',
    `The ${names[program]} is not part of the Baori plugin, so this cannot run from it. Run npm install baori in your project, then run the baori command there in a terminal.`,
  )
}

/** A program that is not the one this baori was released with. It was never started. */
export function programMismatch(at: ProgramAt): BuildError {
  return new BuildError(
    'guard-mismatch',
    `The ${names[at.program]} in ${at.package} does not match baori ${at.version}, so it was not started. ${reinstall}`,
  )
}

/** A machine no release builds the programs for. */
export function programNoPlatform(
  program: Program,
  { here, known }: { readonly here: string; readonly known: readonly string[] },
): BuildError {
  return new BuildError(
    'guard-no-platform',
    `There is no ${names[program]} for ${here}. Baori runs on ${known.join(', ')}. On Windows, run it inside WSL.`,
  )
}

/** A program the system refused to run, with the system's own reason. */
export function programCannotStart(program: Program, file: string, reason: string): BuildError {
  return new BuildError(
    'guard-cannot-start',
    `The ${names[program]} could not start: the system refused to run ${file} (${reason}). Keep the project on a disk that allows programs to run, then install and run the command again.`,
  )
}

/** A program whose header is for another system or processor. The system is never asked, so it was not started. */
export function programCannotRun(program: Program, file: string, reason: string): BuildError {
  return new BuildError(
    'guard-cannot-start',
    `The ${names[program]} was not started, as ${file} cannot run on this machine: ${reason}. This version of baori carries a program that does not fit this machine, so install another version of baori and report this to the Baori project.`,
  )
}

/** Stops with the system's reason when a run of the guard never started; a run that started passes. */
export function refuseUnstarted(
  file: string,
  run: { readonly status: number | null; readonly pid: number; readonly error?: Error },
): void {
  if (run.error === undefined || run.pid !== 0) return
  throw programCannotStart('guard', file, run.error.message)
}
