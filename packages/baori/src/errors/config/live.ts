import { BuildError } from '../BuildError.js'

export function devLiveGrey(connections: readonly string[]): BuildError {
  return new BuildError(
    'dev-live-grey',
    `baori dev --live needs every model connection green, and ${connections.join(', ')} ` +
      'is not. Set the key in .env or the environment, then start again. Nothing was started.',
  )
}

export function devLiveNoModels(): BuildError {
  return new BuildError(
    'dev-live-no-models',
    'baori dev --live found no .baori/models.json. Add config/models.ts, then start again.',
  )
}
