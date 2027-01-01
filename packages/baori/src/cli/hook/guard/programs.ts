/** Which program a shell command starts and with which options, past the words that only start another program. */
import { basename } from 'node:path'

import { ShellReader } from './shell-words.js'
import type { Known, SimpleCommand } from './simple-command.js'

/** The simple commands of a command line, in the order they stand, those of its substitutions among them. */
export function commandsIn(text: string, known: Known = {}): readonly SimpleCommand[] {
  const reader = new ShellReader(text, known)
  reader.read(false)
  return reader.commands.filter(
    ({ words, targets, documents }) => words.length + targets.length + documents.length > 0,
  )
}

const shells = new Set(['sh', 'bash', 'zsh', 'dash', 'ksh', 'eval'])
const starters = new Set(
  '! then do else elif if while until sudo env time nohup command builtin exec nice xargs timeout stdbuf npx busybox'.split(
    ' ',
  ),
)
const searchers = [
  ...['grep', 'egrep', 'fgrep', 'zgrep', 'bzgrep', 'xzgrep', 'ggrep', 'rgrep', 'ugrep', 'ug'],
  ...['rg', 'ag', 'ack', 'find', 'gfind', 'fd', 'fdfind'],
]
const known = new Set([...shells, ...searchers, 'git', 'cd', 'pushd'])
const assignment = /^\w+=/u

/** A program by its bare name and the words after it. */
export interface Program {
  readonly name: string
  readonly args: readonly string[]
}

const nameOf = (word: string): string => basename(word).toLowerCase()

/** The program a command runs: past assignments and past words such as sudo, env or xargs with their options. */
export function programOf(words: readonly string[]): Program {
  let at = words.findIndex((word) => !assignment.test(word))
  while (at !== -1 && starters.has(nameOf(words[at] ?? ''))) {
    const named = words.findIndex((word, index) => index > at && known.has(nameOf(word)))
    const plain = words.findIndex(
      (word, index) => index > at && !/^-|^\d|^\{\}$/u.test(word) && !assignment.test(word),
    )
    const next = named === -1 ? plain : named
    if (next === -1) break
    at = next
  }
  return at === -1
    ? { name: '', args: [] }
    : { name: nameOf(words[at] ?? ''), args: words.slice(at + 1) }
}

/** The command line a shell is told to run with -c, or eval with its words. */
function toldTo({ name, args }: Program): string | undefined {
  if (!shells.has(name)) return undefined
  if (name === 'eval') return args.join(' ')
  const flag = args.findIndex((word) => /^-[a-z]*c[a-z]*$/u.test(word))
  return flag === -1 ? undefined : args[flag + 1]
}

/** The commands of a line, with those a shell inside it is told to run, or is given in a here-document. */
export function everyCommand(text: string, values: Known, left = 3): readonly SimpleCommand[] {
  const commands = commandsIn(text, values)
  if (left === 0) return commands
  return commands.flatMap((command) => {
    const program = programOf(command.words)
    const given = shells.has(program.name) ? command.documents : []
    const inner = [toldTo(program) ?? '', ...given].filter((one) => one !== '')
    return [command, ...inner.flatMap((one) => everyCommand(one, values, left - 1))]
  })
}

/** One option: its name without dashes, and its value when it takes one. */
export interface Option {
  readonly name: string
  readonly value?: string
}

/** The options of a program and its other words. `valued` holds the names of the options that take a value. */
export interface Parsed {
  readonly options: readonly Option[]
  readonly rest: readonly string[]
}

const letterOptions = (word: string, valued: ReadonlySet<string>, next: string): Option[] => {
  const options: Option[] = []
  for (let at = 1; at < word.length; at += 1) {
    const name = word.charAt(at)
    if (!valued.has(name)) options.push({ name })
    else return [...options, { name, value: word.slice(at + 1) || next }]
  }
  return options
}

const longOption = (word: string, valued: ReadonlySet<string>, next: string): Option => {
  const [name = '', ...value] = word.slice(2).split('=')
  if (value.length > 0) return { name, value: value.join('=') }
  return valued.has(name) ? { name, value: next } : { name }
}

export function parsed(args: readonly string[], valued: ReadonlySet<string>): Parsed {
  const options: Option[] = []
  const rest: string[] = []
  for (let at = 0; at < args.length; at += 1) {
    const word = args[at] ?? ''
    const next = args[at + 1] ?? ''
    if (word === '--') return { options, rest: [...rest, ...args.slice(at + 1)] }
    if (!/^-./u.test(word)) {
      rest.push(word)
      continue
    }
    const found = word.startsWith('--')
      ? [longOption(word, valued, next)]
      : letterOptions(word, valued, next)
    options.push(...found)
    const last = found.at(-1)
    if (last !== undefined && valued.has(last.name) && !attached(word, last)) at += 1
  }
  return { options, rest }
}

/** Whether the value of an option stood in the same word. */
const attached = (word: string, { name }: Option): boolean =>
  word.startsWith('--')
    ? word.includes('=')
    : !word.endsWith(name) || word.indexOf(name) < word.length - 1
