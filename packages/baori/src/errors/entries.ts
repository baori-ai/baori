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

export function badRateLimit(text: string): BuildError {
  return new BuildError(
    'entry-bad-rate-limit',
    `The rate limit '${text}' is not a whole count per sec, min, hour or day. Write it like '60/min'.`,
  )
}

export function badGroup(sentence: string): BuildError {
  return new BuildError('entry-bad-group', `The group's ${sentence}.`)
}

export function openWithoutPublic(where: string): BuildError {
  return new BuildError(
    'entry-open-without-public',
    `${where} is reached by none but is not marked .public(). Mark the open route with .public(), or use by: 'api-key'.`,
  )
}

export function publicRateLimit(where: string): BuildError {
  return new BuildError(
    'entry-public-rate-limit',
    `${where} is public and has a rate limit, which counts per key and a public call has none. Remove the rate limit or the .public().`,
  )
}

export function nestedGroup(): BuildError {
  return badGroup('body opens another group; groups do not nest, so give each its own entry.group')
}
