/**
 * Reads a shell command line into its simple commands and their words, far enough to see which paths it names: quotes,
 * escapes, substitutions, pipelines and here-documents. It runs nothing and expands no wildcard.
 */

import type { Known, SimpleCommand } from './simple-command.js'

/** Stands in a word for a value this reader cannot know, such as $name or $(command). */
export const UNKNOWN = '\0'

const variable = /^(?:\{[^}]*\}|[A-Za-z_]\w*|[0-9@*#?$!-])/u
const documentEnd = /^<(?!<)-?[ \t]*(?:'([^']*)'|"([^"]*)"|\\?([^\s;&|<>()]+))/u

/** Reads one command line, or one substitution in it. */
export class ShellReader {
  readonly commands: SimpleCommand[] = []
  private at = 0
  private word: string | undefined
  private pipelines = 0
  private toTarget = false
  private readonly pending: { command: SimpleCommand; end: string }[] = []
  private readonly text: string
  private readonly known: Known

  constructor(text: string, known: Known) {
    this.text = text
    this.known = known
  }

  /** Reads commands up to the end of the text, or to the bracket that closes a substitution. */
  read(substituted: boolean): void {
    this.pipelines += 1
    let command = this.started(substituted, this.pipelines)
    while (this.at < this.text.length) {
      const char = this.text.charAt(this.at)
      if (char === ')' && substituted) break
      if (this.ends(char)) command = this.next(char, command)
      else this.step(char, command)
    }
    this.finish(command)
    this.at += 1
  }

  /** Whether a character ends a command. A brace inside a word, as in {a,b}/c, is part of the word. */
  private ends(char: string): boolean {
    if (!'\n;&|(){}'.includes(char)) return false
    if (char !== '{' && char !== '}') return true
    return this.word === undefined && /^(?:\s|;|$)/u.test(this.text.slice(this.at + 1))
  }

  private next(char: string, command: SimpleCommand): SimpleCommand {
    this.finish(command)
    this.at += 1
    if (char === '\n') this.documents()
    const piped = char === '|' && this.text.charAt(this.at) !== '|'
    if (!piped) this.pipelines += 1
    return this.started(command.substituted, piped ? command.pipeline : this.pipelines)
  }

  private started(substituted: boolean, pipeline: number): SimpleCommand {
    const command = { words: [], targets: [], documents: [], pipeline, substituted }
    this.commands.push(command)
    return command
  }

  private finish(command: SimpleCommand): void {
    if (this.word === undefined) return
    if (this.toTarget) command.targets.push(this.word)
    else command.words.push(this.word)
    this.toTarget = false
    this.word = undefined
  }

  private add(text: string): void {
    this.word = (this.word ?? '') + text
  }

  private step(char: string, command: SimpleCommand): void {
    this.at += 1
    if (char === ' ' || char === '\t') this.finish(command)
    else if (char === '#' && this.word === undefined) this.at = this.lineEnd()
    else if (char === '<' || char === '>') this.redirect(char, command)
    else if (char === "'") this.add(this.upTo("'"))
    else if (char === '"') this.quoted()
    else this.plain(char)
  }

  private plain(char: string, bare = true): void {
    if (char === '$') this.dollar()
    else if (char === '`') this.backticks()
    else if (char === '\\') this.escaped(bare)
    else this.add(char)
  }

  /** A backslash: the next character as it is, and nothing for an escaped line end. */
  private escaped(always: boolean): void {
    const next = this.text.charAt(this.at)
    this.at += 1
    if (next !== '\n') this.add(always || '"\\$`'.includes(next) ? next : `\\${next}`)
  }

  private lineEnd(): number {
    const end = this.text.indexOf('\n', this.at)
    return end === -1 ? this.text.length : end
  }

  private upTo(end: string): string {
    const close = this.text.indexOf(end, this.at)
    const stop = close === -1 ? this.text.length : close
    const found = this.text.slice(this.at, stop)
    this.at = stop + 1
    return found
  }

  private quoted(): void {
    this.add('')
    while (this.at < this.text.length) {
      const char = this.text.charAt(this.at)
      this.at += 1
      if (char === '"') return
      this.plain(char, false)
    }
  }

  private dollar(): void {
    const next = this.text.charAt(this.at)
    if (next === '(' || next === "'") {
      this.at += 1
      if (next === '(') this.nested()
      else this.add(this.upTo("'"))
      return
    }
    const name = variable.exec(this.text.slice(this.at, this.at + 200))?.[0] ?? ''
    this.at += name.length
    const known = this.known[name.replace(/^\{(\w+)\}$/u, '$1')]
    this.add(name === '' ? '$' : (known ?? UNKNOWN))
  }

  /** Reads $(...) or <(...) as commands of their own; what they print is not known. */
  private nested(): void {
    const before = this.word ?? ''
    this.word = undefined
    this.read(true)
    this.word = before + UNKNOWN
  }

  private backticks(): void {
    const inner = new ShellReader(this.upTo('`'), this.known)
    inner.pipelines = this.pipelines
    inner.read(true)
    this.pipelines = inner.pipelines
    this.commands.push(...inner.commands)
    this.add(UNKNOWN)
  }

  private redirect(char: string, command: SimpleCommand): void {
    if (/^\d+$/u.test(String(this.word))) this.word = undefined
    this.finish(command)
    const rest = this.text.slice(this.at, this.at + 200)
    const document = char === '<' ? documentEnd.exec(rest) : null
    if (document !== null) this.pending.push({ command, end: document.slice(1).join('') })
    this.at += document?.[0].length ?? /^[<>&]*\(?/u.exec(rest)?.[0].length ?? 0
    if (document !== null) return
    if (rest.startsWith('(')) this.nested()
    else this.toTarget = true
  }

  /** The here-documents announced on the line that just ended. */
  private documents(): void {
    for (const { command, end } of this.pending.splice(0)) {
      const lines: string[] = []
      while (this.at < this.text.length) {
        const line = this.upTo('\n')
        if (line.replace(/^\t+/u, '') === end) break
        lines.push(line)
      }
      command.documents.push(lines.join('\n'))
    }
  }
}
