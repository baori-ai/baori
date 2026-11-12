import type { Knowledge as KnowledgeClass } from '../knowledge/Knowledge.js'
import { registerFake } from './registry.js'

/** Sample documents of a knowledge set's connection sources, by document id, as text with headings. */
export const Knowledge = {
  fake(cls: new () => KnowledgeClass, documents: Readonly<Record<string, string>>): void {
    registerFake('knowledge', cls, { documents })
  },
} as const
