import { baoriVersion } from '../connector-workflow.js'

const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

const step = `import { CodeStep } from 'baori'
import { z } from 'zod'

/** Trims a text and makes every run of white space one space. */
export class TidyText extends CodeStep {
  key = 'tidyText'
  title = 'Tidy the text'
  output = z.object({ text: z.string() })

  run({ text }) {
    return { text: text.trim().replace(/\\s+/gu, ' ') }
  }
}
`

const types = `import { CodeStep } from 'baori'
import type { z } from 'zod'

/** Trims a text and makes every run of white space one space. */
export declare class TidyText extends CodeStep {
  readonly key: 'tidyText'
  readonly title: string
  readonly output: z.ZodObject<{ text: z.ZodString }>
  run(input: { readonly text: string }): { text: string }
}
`

const stepTest = `import assert from 'node:assert/strict'
import { test } from 'node:test'

import { TidyText } from '../index.js'

void test('a text loses the white space around it and keeps one space between words', () => {
  assert.deepEqual(new TidyText().run({ text: '  two \\n words ' }), { text: 'two words' })
})
`

const readme = (name: string): string => `# ${name}

Steps for Baori agents. The package is private: \`private\` in package.json keeps npm from publishing it.

## Steps

| Step | What it does |
| --- | --- |
| \`TidyText\` | Trims a text and makes every run of white space one space. |

## Use it

Install the folder in your app, import the step and add \`.step(TidyText).with((c) => ({ text: c.input.text }))\` to a flow.

## Check it

Run \`npm install\` once, then \`npm test\`.
`

/** The files of a private package with one step and its test. It is plain JavaScript, as Node loads no TypeScript from node_modules. */
export function stepPackageFiles(name: string): Record<string, string> {
  return {
    'package.json': json({
      name,
      version: '0.1.0',
      description: 'Steps for Baori agents.',
      private: true,
      type: 'module',
      sideEffects: false,
      engines: { node: '>=25' },
      main: './index.js',
      types: './index.d.ts',
      exports: { '.': { types: './index.d.ts', import: './index.js' } },
      files: ['index.js', 'index.d.ts', 'README.md'],
      scripts: { test: 'node --test' },
      peerDependencies: { baori: baoriVersion, zod: '^4.6.0' },
    }),
    'index.js': step,
    'index.d.ts': types,
    'README.md': readme(name),
    'test/step.test.js': stepTest,
  }
}
