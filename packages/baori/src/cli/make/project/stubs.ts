import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { makeStubWord } from '../../../errors/make/make.js'

/** The folder of a project that holds its own templates, written by baori stub:publish. */
const STUBS_FOLDER = 'stubs'

/** The words a template can hold as {{word}}, each with the text it becomes. */
export type StubWords = Readonly<Record<string, string>>

/** A template by its name, which is its path under stubs/ without the .stub ending, and its built-in text. */
export interface Stub {
  readonly name: string
  readonly text: string
}

/** Where a project keeps its own copy of a template. */
export const stubFile = (name: string): string => join(STUBS_FOLDER, `${name}.stub`)

function fill(name: string, template: string, words: StubWords): string {
  return template.replace(/\{\{([A-Za-z-]+)\}\}/gu, (_, word: string) => {
    if (!Object.hasOwn(words, word)) throw makeStubWord(stubFile(name), word, Object.keys(words))
    return words[word] ?? ''
  })
}

/** The project's own copy of a template with every word filled in, or nothing when it has none. */
export function ownStub(root: string, name: string, words: StubWords): string | undefined {
  const own = join(root, stubFile(name))
  return existsSync(own) ? fill(name, readFileSync(own, 'utf8'), words) : undefined
}

/** A template with every word filled in: the project's own copy when it has one, else the built-in text. */
export const filled = (root: string, { name, text }: Stub, words: StubWords): string =>
  ownStub(root, name, words) ?? fill(name, text, words)
