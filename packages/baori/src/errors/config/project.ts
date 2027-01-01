import { BuildError } from '../BuildError.js'

export function configReadsEnv(names: readonly string[]): BuildError {
  return new BuildError(
    'config-reads-env',
    `baori.config.ts reads the environment variable ${names.join(', ')}, and it is read sealed ` +
      'with no environment, so the value is never there. Write the value into baori.config.ts; a ' +
      "connection setting goes in config/ with env('NAME').",
  )
}

export function configNotData(why: string): BuildError {
  return new BuildError(
    'config-not-data',
    `The config export of baori.config.ts is not plain data: ${why}. Give a namespace and the ` +
      'memory retention as plain values.',
  )
}

export function badDeadline(path: string, value: unknown): BuildError {
  return new BuildError(
    'config-bad-deadline',
    `baori.config.ts sets ${path} = ${JSON.stringify(value)}, but a deadline is a ` +
      "duration such as '30m', '24h' or '7d'. Write it that way, or leave it out for the default.",
  )
}

export function badParkThreshold(value: unknown): BuildError {
  return new BuildError(
    'config-bad-park-threshold',
    `baori.config.ts sets parkThresholdSeconds = ${JSON.stringify(value)}, but it is a positive whole ` +
      'number of seconds, such as 30. Write it that way, or leave it out for 30.',
  )
}

export function badProfile(value: unknown): BuildError {
  return new BuildError(
    'config-bad-profile',
    `baori.config.ts sets profile = ${JSON.stringify(value)}, but the only time profile is ` +
      "'test-fast'. Write that, or leave it out for normal time.",
  )
}

export function badRunFolderDays(value: unknown): BuildError {
  return new BuildError(
    'config-bad-run-folder-days',
    `baori.config.ts sets runFolderDays = ${JSON.stringify(value)}, but it is a positive whole ` +
      'number of days, such as 14. Write it that way, or leave it out for 14.',
  )
}

export function badDisclosure(path: string, why: string): BuildError {
  return new BuildError(
    'config-bad-disclosure',
    `baori.config.ts sets ${path}, but ${why}. Give one sentence that says this is an AI agent, ` +
      'or leave disclosure out for the one baori says.',
  )
}
