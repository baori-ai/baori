/** The paths a shell command names, and the folders it may be in when it names them. */
import { existsSync } from 'node:fs'
import { homedir } from 'node:os'
import { isAbsolute, relative, sep } from 'node:path'

import { topOf } from '../../../sandbox/app-home.js'
import { ignoreGlob } from './ignore-glob.js'
import { everyCommand, programOf } from './programs.js'
import { placeOf, type Reach, type Reached } from './reach.js'
import { searchOf } from './search/searches.js'
import { UNKNOWN } from './shell-words.js'
import type { SimpleCommand } from './simple-command.js'

/** The commands of a line a tool was given, in the folder the tool is in. */
export const lineOf = (text: string, folder: string): readonly SimpleCommand[] =>
  everyCommand(text, { HOME: homedir(), PWD: folder })

const moving = new Set(['cd', 'pushd'])
const folderOption = /^(?:-C|--directory|--cwd|--chdir|--prefix)(?:=(.*))?$/u

/** True when a command only goes to another folder. */
export const onlyMoves = ({ words }: SimpleCommand): boolean => moving.has(programOf(words).name)

/**
 * The folders a search of the line starts from: the one the last "cd" before it went to, when the line is plain enough
 * to follow, else every folder the line can be in.
 */
export function foldersAt(
  line: readonly SimpleCommand[],
  search: SimpleCommand,
  { text, all }: { readonly text: string; readonly all: readonly string[] },
): readonly string[] {
  const before = line.slice(0, line.indexOf(search))
  const moves = before.filter(onlyMoves)
  const plain = moves.every(
    ({ words, pipeline }) =>
      words.length === 2 &&
      !/^-|[*?\0]/u.test(words[1] ?? '') &&
      line.filter((one) => one.pipeline === pipeline).length === 1,
  )
  const hidden = before.some(({ words }) => /^(?:popd|eval|source|\.|.*sh)$/u.test(words[0] ?? ''))
  if (!plain || hidden || /[()]|\|\||(?<![>&])&(?![&>])/u.test(text)) return all
  let at = all[0] ?? '.'
  for (const { words } of moves) {
    const place = placeOf(resolved(words[1] ?? '', at))
    at = existsSync(place) ? place : at
  }
  return [at]
}

/** The folders a command says it goes to, or works in. */
function goneTo({ words }: SimpleCommand): string[] {
  const { name, args } = programOf(words)
  const told = args.map((word, index) => {
    const before = folderOption.exec(args[index - 1] ?? '')
    if (moving.has(name) || (before !== null && before[1] === undefined)) return word
    return folderOption.exec(word)?.[1] ?? ''
  })
  return told.filter((one) => one !== '' && !one.includes(UNKNOWN))
}

/** Every folder a line of commands can be in: the one it starts in, and each one it says it goes to. */
export function foldersOf(line: readonly SimpleCommand[], start: string): string[] {
  const folders = new Set([start])
  for (const to of line.flatMap(goneTo)) {
    const places = [...folders].slice(0, 20).map((from) => placeOf(resolved(to, from)))
    for (const place of places.filter((one) => existsSync(one))) folders.add(place)
  }
  return [...folders]
}

const resolved = (path: string, folder: string): string =>
  isAbsolute(path) ? path : `${folder}${sep}${path}`

/** Commands of git that take names of branches, and those that take a message. */
const branches = new Set(['push', 'fetch', 'pull', 'branch', 'tag', 'merge', 'rebase'])
const messages = new Set(['commit', 'notes', 'stash'])
const message = /^(?:-[a-z]*m|--message|--body|--title|-b|-t)(?:=|$)/u
const leftOut = /^--(?:exclude|ignore)[\w-]*$/u
const runners = new Set(['npm', 'pnpm', 'yarn', 'bun'])

/** Whether a word is a text or a name by what stands before it, such as a commit message or the name of a script. */
function isNoPath(name: string, command: string, before: string): boolean {
  if (runners.has(name)) return /^(?:run|run-script)$/u.test(before)
  return (name === 'gh' || (name === 'git' && messages.has(command))) && message.test(before)
}

/** The words of a command that may be paths: not what a search looks for or leaves out, a message, or a branch. */
function pathWords(command: SimpleCommand, line: readonly SimpleCommand[]): readonly string[] {
  const search = searchOf(command, line)
  if (search !== undefined) return search.paths.filter((word) => !word.startsWith('!'))
  const { name, args } = programOf(command.words)
  if (moving.has(name)) return args
  const verb = args.findIndex(
    (word, index) => !word.startsWith('-') && !/^-[Cc]$/u.test(args[index - 1] ?? ''),
  )
  const told = args[verb] ?? ''
  if (name === 'git' && branches.has(told)) return args.slice(0, verb)
  return command.words.filter((word, index) => {
    const before = command.words[index - 1] ?? ''
    if (word.startsWith('!') || leftOut.test(before)) return false
    return !leftOut.test(word.split('=')[0] ?? '') && !isNoPath(name, told, before)
  })
}

/** A piece of text that may name a path; `anywhere` when what it is taken from is not known, or is the top for git. */
interface Piece {
  readonly text: string
  readonly anywhere: boolean
}

const quotedIn = /(["'`])([^"'`\s]+)\1/gu

/** The pieces of a word that may be a path: all of it, and its parts. In a text with spaces only what looks like one. */
function piecesOf(word: string, ofGit: boolean): Piece[] {
  const parts = word.split(/[\s'"`()<>;|&,:={}@[\]\0]+/u)
  const slashed = parts.filter((part) => /[/\\]/u.test(part))
  const anywhere = word.includes(UNKNOWN) || (ofGit && word.includes(':'))
  const quoted = [...word.matchAll(quotedIn)].map((one) => one[2] ?? '')
  const whole = [word, word.replace(/^-[A-Za-z]/u, '')]
  const bare = word.includes(':') && !ofGit ? slashed : parts
  const texts = /\s/u.test(word) ? [...slashed, ...quoted] : [...whole, ...bare]
  return texts.filter((text) => text !== '').map((text) => ({ text, anywhere }))
}

/** What a here-document holds is data for cat and git, and may be a program for anything else. */
const dataFor = new Set(['cat', 'git', 'gh'])

/** Every piece of text in a line that may name a path. */
function textsOf(line: readonly SimpleCommand[]): Piece[] {
  const isData = ({ pipeline }: SimpleCommand): boolean =>
    line.every((one) => one.pipeline !== pipeline || dataFor.has(programOf(one.words).name))
  return line.flatMap((command) => {
    const ofGit = programOf(command.words).name === 'git'
    const documents = isData(command) ? [] : command.documents
    return [...pathWords(command, line), ...command.targets, ...documents].flatMap((word) =>
      piecesOf(word, ofGit),
    )
  })
}

/** Whether a piece with a wildcard can stand for the app folder: some letter of its name must be given. */
function wildlyNames(piece: string, folder: string, app: string): boolean {
  if (!/[*?[]/u.test(piece)) return false
  const whole = relative(isAbsolute(piece) ? sep : folder, app).split(sep)
  const given = piece.split('/').filter((part) => !['', '.', '**'].includes(part))
  const way = piece.startsWith('**/') ? whole.slice(-1) : whole
  const start = given.slice(0, way.length)
  if (start.length < way.length || !/\w/u.test(start.at(-1) ?? '')) return false
  return ignoreGlob(`/${start.join('/')}`).test(way.join('/'))
}

/** What one piece of text reaches from a folder, also as a wildcard for the app beside the session. */
function reachedBy({ text, anywhere }: Piece, folder: string, reach: Reach): Reached | undefined {
  const path = anywhere ? text.replace(/^[/\0]+/u, '') : text
  const found = reach.at(text, folder) ?? reach.at(path, folder)
  const near = reach.near()
  if (found !== undefined || near === undefined) return found
  if (/\.baori[/\\]+(?:cases|\*)/iu.test(text)) return { app: near, savedCase: true }
  return wildlyNames(path, folder, near) ? { app: near, savedCase: false } : undefined
}

/** The guarded app or saved case a line of commands names, from any folder it can be in. */
export function namedIn(
  line: readonly SimpleCommand[],
  folders: readonly string[],
  reach: Reach,
): Reached | undefined {
  const near = reach.near()
  const everywhere = near === undefined ? folders : [...folders, topOf(near)]
  for (const piece of textsOf(line))
    for (const folder of piece.anywhere ? everywhere : folders) {
      const found = reachedBy(piece, folder, reach)
      if (found !== undefined) return found
    }
  return undefined
}
