import { BuildError } from './BuildError.js'

export function laterKind(way: string): BuildError {
  return new BuildError(
    'entry-later-kind',
    `The way in ${way} is not offered yet: chat is later work. Use http, http:/path or mcp.`,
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

export function entriesFolderMissing(
  agent: string,
  kinds: readonly string[],
  file: string,
): BuildError {
  return new BuildError(
    'entries-folder-missing',
    `${agent} may be reached by ${kinds.join(', ')} in ${file}, but the project has no entries/ folder. ` +
      `Add entries/agents.ts with an entry(...) line for it, or remove the kinds.`,
  )
}

export function entriesFileFailed(file: string, reason: string): BuildError {
  return new BuildError(
    'entries-file-failed',
    `${file} stopped while the build ran it: ${reason}. Fix the file so it only registers ways in.`,
  )
}

export function unknownEntryAgent(file: string, cls: string): BuildError {
  return new BuildError(
    'entry-unknown-agent',
    `${file} registers a way into ${cls}, which is no agent of this project. Name the default export of an agent's class file under app/.`,
  )
}

export function syncUngranted(file: string, set: string): BuildError {
  return new BuildError(
    'entry-sync-ungranted',
    `${file} schedules a sync of the knowledge set ${set}, which no agent's agent.yaml grants. Add ${set}:read to the knowledge list of the agent whose month budget pays for its embeddings.`,
  )
}

export function invalidEntries(problems: string): BuildError {
  return new BuildError(
    'invalid-entries',
    `The compiled entries do not match the entries schema: ${problems}. This is a bug in Baori; please report it.`,
  )
}

export function undeclaredKind(
  { agent, kind, file }: { agent: string; kind: string; file: string },
  manifest: string,
): BuildError {
  return new BuildError(
    'entry-undeclared-kind',
    `${file} routes ${agent} by ${kind}, but ${manifest} does not list ${kind} under entry. Add it there, or remove the route.`,
  )
}

export function duplicatePath(path: string, first: string, second: string): BuildError {
  return new BuildError(
    'entry-duplicate-path',
    `Two routes claim the http path ${path}: one in ${first} and one in ${second}. Give one of them another path.`,
  )
}

export function reservedPath(path: string, file: string): BuildError {
  return new BuildError(
    'entry-reserved-path',
    `${file} routes the http path ${path}, which the guard keeps for itself (/, /api/, /assets/ and /mcp). Pick another path.`,
  )
}

export function scheduleInput(agent: string, file: string, fields: readonly string[]): BuildError {
  return new BuildError(
    'entry-schedule-input',
    `${file} schedules ${agent}, but a scheduled run starts with input {} and ${agent} requires ${fields.join(', ')}. Make those fields optional, or route it another way.`,
  )
}

export function openRouteTarget(
  { kind, address, file }: { kind: string; address: string; file: string },
  target: string,
): BuildError {
  return new BuildError(
    'entry-open-route-target',
    `${file} marks the ${kind} route ${address} .public(), which only localhost dev accepts, and this build is for ${target}. Remove .public() and give callers a key.`,
  )
}
