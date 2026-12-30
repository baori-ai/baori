import { BuildError } from '../BuildError.js'

export function badDisclosure(path: string, why: string): BuildError {
  return new BuildError(
    'config-bad-disclosure',
    `baori.config.ts sets ${path}, but ${why}. Give one sentence that says this is an AI agent, ` +
      'or leave disclosure out for the one baori says.',
  )
}
