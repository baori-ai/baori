import type { CatalogCode } from '../../src/index.js'
import { recall, run, withNotes } from './memory-error-cases.js'

/** The catalog cases of memory shapes, purpose sentences and the committed shape record. */
export const memoryShapeCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] =
  [
    [
      'store-no-purpose',
      'a memory class with no purpose',
      withNotes(
        `  override readonly subject = 'customer'\n  override readonly shape = z.object({})`,
      ),
    ],
    [
      'memory-free-text',
      'a text field with no length limit',
      withNotes(
        `  override readonly subject = 'customer'\n  override readonly shape = z.object({ note: z.string().optional() })`,
      ),
    ],
    [
      'memory-field-required',
      'a field with no default',
      withNotes(
        `  override readonly subject = 'customer'\n  override readonly shape = z.object({ seen: z.boolean() })`,
      ),
    ],
    [
      'memory-shape-changed',
      'a committed field the shape dropped',
      run({
        flow: recall,
        files: {
          '.baori/memory/customer-notes.json': JSON.stringify({
            memory: 'customer-notes',
            shape: { properties: { mood: { type: 'string' } } },
          }),
        },
      }),
    ],
    [
      'memory-record-unreadable',
      'a shape record that is not JSON',
      run({ flow: recall, files: { '.baori/memory/customer-notes.json': '{' } }),
    ],
  ]
