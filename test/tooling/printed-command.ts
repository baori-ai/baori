import { execFileSync } from 'node:child_process'

/**
 * The words sh makes of a printed command made of bare words, single-quoted parts and \' between them, the only
 * quoting the dev banner prints. Anything else a shell would read another way (a double quote, another backslash, $, a
 * backtick, ;, |, &, a redirect, or an unquoted * ? [ ] { } ~ # that sh or zsh expands or reads as a comment) is
 * refused, so a printed command that only works through one shell fails here.
 */
export const shellWords = (command: string): string[] => {
  const words: string[] = []
  let rest = command.trim()
  while (rest !== '') {
    const word = /^(?:[^\s'"\\$`;|&<>()*?[\]{}~#]+|'[^']*'|\\')+/u.exec(rest)?.[0]
    if (word === undefined)
      throw new Error(
        `the printed command holds more than bare and single-quoted words: ${command}`,
      )
    words.push(word.replace(/'([^']*)'|\\'/gu, (_, inner?: string) => inner ?? "'"))
    rest = rest.slice(word.length).trimStart()
  }
  return words
}

/** Runs a printed curl command with the words sh would give it, with no shell between. */
export const runPrinted = (command: string): string => {
  const [tool, ...args] = shellWords(command)
  if (tool !== 'curl') throw new Error(`the printed command is not a curl command: ${command}`)
  return execFileSync('curl', args, { encoding: 'utf8' })
}
