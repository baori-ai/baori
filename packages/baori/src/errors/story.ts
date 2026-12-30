import { BuildError } from './BuildError.js'

/** The codes of baori story, for the error catalog. */
export const storyCodes = [
  'story-no-guard',
  'story-not-fakes',
  'story-real-model',
  'story-unknown-run',
  'story-run-open',
  'story-no-template',
] as const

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

export function storyRealModel(): BuildError {
  return new BuildError(
    'story-real-model',
    'This run called a real model, so it is not saved as a story. Run it on fakes to save one.',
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
