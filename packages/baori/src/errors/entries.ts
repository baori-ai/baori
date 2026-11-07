import { BuildError } from './BuildError.js'

export function laterKind(way: string): BuildError {
  return new BuildError(
    'entry-later-kind',
    `The way in ${way} is not offered yet: webhooks and chat are later work. Use http, http:/path or mcp.`,
  )
}

export function badWay(way: string): BuildError {
  return new BuildError(
    'entry-bad-way',
    `The way in ${way} is not one entry() reads. Write http, http:/path starting with a slash, or mcp.`,
  )
}

export function badSchedule(sentence: string): BuildError {
  return new BuildError('entry-bad-schedule', `The schedule ${sentence}.`)
}
