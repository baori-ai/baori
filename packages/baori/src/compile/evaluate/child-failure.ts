import { realpathSync } from 'node:fs'

const keptStderr = 1 << 16
const keptCause = 300
const crashEnd = '\nNode.js v'
const errorLine = /^\w*Error(?: \[\w+\])?: .*$/gm
const refusal = /^ {2}code: 'ERR_ACCESS_DENIED',\n {2}permission: '(\w+)'/m
const outsidePath = /(?<![\w.:/-])(?:file:\/\/|[A-Za-z]:[\\/]|\/)[^\s'"`,;)]+/g
const value = `(?:bearer\\s+)?(?:"[^"]*"|'[^']*'|\\S+)`
const named = new RegExp(
  `\\b([\\w-]*(?:token|secret|password|key|authorization|email)[\\w-]*)\\s*[=:]\\s*${value}`,
  'gi',
)
const inUrl = /\/\/[^\s/@]+@/g
const longRun = /[\w+/=-]{40,}/g

interface Stopped {
  readonly code?: unknown
  readonly killed?: unknown
  readonly stderr?: unknown
}

function stoppedOf(error: unknown): Stopped {
  return typeof error === 'object' && error !== null ? error : {}
}

/** What the child wrote to stderr before it stopped. */
export function stderrOf(error: unknown): string {
  const { stderr } = stoppedOf(error)
  return typeof stderr === 'string' ? stderr : ''
}

function clean(line: string, root: string): string {
  const project = realpathSync(root)
  return line
    .replaceAll(`file://${project}/`, '')
    .replaceAll(`${project}/`, '')
    .replace(outsidePath, '<a path outside the project>')
    .replace(named, '$1=<hidden>')
    .replace(inUrl, '//<hidden>@')
    .replace(longRun, '<hidden>')
    .slice(0, keptCause)
    .replace(/\.+$/, '')
}

/**
 * The cause of a crash, from the lines Node prints for it. Stderr also holds what project code
 * printed, the source line and the error's fields, so only the error's own line is read.
 */
function causeIn(stderr: string, root: string): string | undefined {
  const tail = stderr.slice(-keptStderr)
  const crash = tail.slice(0, Math.max(tail.lastIndexOf(crashEnd), 0))
  const permission = refusal.exec(crash)?.[1]
  if (permission !== undefined) {
    return `it stopped because Node's permission model refused ${permission} (ERR_ACCESS_DENIED)`
  }
  const line = [...crash.matchAll(errorLine)].at(-1)?.[0]
  return line === undefined ? undefined : `it stopped on ${clean(line, root)}`
}

/** Why the child gave no answer, in words a person can read and act on. */
export function reasonOf(error: unknown, root: string): string {
  if (error instanceof SyntaxError) {
    return 'it printed to standard output or exited early, so its answer could not be read'
  }
  const { code, killed } = stoppedOf(error)
  if (code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER') return 'it printed more output than Baori keeps'
  if (killed === true) return 'it ran longer than the time limit'
  return (
    causeIn(stderrOf(error), root) ??
    'the evaluator stopped before it finished, with no error Baori could read'
  )
}
