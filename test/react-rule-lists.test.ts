import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { assertJudged, inSrc, root } from './rule-support/react-rule-harness.js'

const COLOR = 'styling/001-no-color-literals'
const STYLE = 'styling/002-style-prop-allowlist'
const COMPONENT = 'components/001-one-component-per-file'

void test('AC-7: the color script flags every literal form, and not tokens or anchors', () => {
  assertJudged(
    COLOR,
    inSrc(
      'Hex3.tsx',
      'Hex4.tsx',
      'Hex6.tsx',
      'Hex8.tsx',
      'HexUpper.tsx',
      'hex.css',
      'rgb.css',
      'rgba.css',
      'hsl.css',
      'hsla.ts',
      'ToKey.ts',
      'ToVariable.ts',
      'Oklch.tsx',
      'oklab.css',
      'lab.css',
      'lch.css',
      'hwb.css',
      'color-function.css',
      'mix.css',
      'named.css',
      'named-upper.css',
      'custom-property.css',
      'NamedObject.ts',
      'NamedFill.tsx',
      'NamedTemplate.ts',
    ),
    inSrc(
      'tokens.css',
      'Box.tsx',
      'Anchor.tsx',
      'selector.css',
      'Clip.tsx',
      'LinkTo.tsx',
      'LinkToLines.tsx',
      'Words.tsx',
      'keywords.css',
      'label.ts',
    ),
  )
})

void test('AC-8: the style script passes transform alone and nothing else', () => {
  assertJudged(
    STYLE,
    inSrc(
      'Painted.tsx',
      'Beside.tsx',
      'Variable.tsx',
      'Spread.tsx',
      'Computed.tsx',
      'SpreadLiteral.tsx',
      'SpreadProps.tsx',
      'SpreadStyleName.tsx',
      'Create.tsx',
      'CreateTs.ts',
      'CreateOnReact.tsx',
      'CreateAlias.tsx',
      'CreateProps.tsx',
      'CreateSpread.tsx',
      'Clone.tsx',
    ),
    inSrc(
      'Moved.tsx',
      'Short.tsx',
      'None.tsx',
      'SpreadMoved.tsx',
      'CreateMoved.tsx',
      'CreatePlain.tsx',
      'DomCreate.ts',
    ),
  )
})

void test('AC-11: the component script flags two components and a wrong file name', () => {
  assertJudged(
    COMPONENT,
    inSrc(
      'Two.tsx',
      'Misnamed.tsx',
      'TwoMemo.tsx',
      'TwoJsx.jsx',
      'Misnamed.jsx',
      'TwoClasses.tsx',
      'ClassBeside.tsx',
      'ClassMisnamed.tsx',
      'ClassExpression.tsx',
      'Anonymous.tsx',
      'AnonymousFunction.tsx',
      'AnonymousClass.tsx',
      'AnonymousMemo.tsx',
      'AnonymousBeside.tsx',
      'Created.tsx',
    ),
    inSrc(
      'Step.tsx',
      'Helper.tsx',
      'Memo.tsx',
      'Wrapped.tsx',
      'Step.test.tsx',
      'plain.tsx',
      'View.jsx',
      'View.test.jsx',
      'Board.tsx',
      'store.tsx',
      'Default.tsx',
      'Late.tsx',
      'LateMemo.tsx',
      'value.tsx',
    ),
  )
})

const ROUTES: readonly (readonly [page: string, id: string, routes: readonly string[]])[] = [
  ['components', 'RL-7e6c', ['another factory', '`Object.assign`', 'computed key']],
  ['state', 'RL-80f5', ['held in a variable first', 'computed key', '`eval`', 'added script tag']],
  [
    'motion',
    'RL-f2d7',
    [
      '`element.animate()`',
      'held in a variable',
      '`style.cssText`',
      'CSS inside a string or template string',
      'script block in HTML',
    ],
  ],
  [
    'styling',
    'RL-cc6b',
    [
      'held in a variable',
      'value on the next line',
      'hex under a `hash`',
      'unkeyed JSON',
      '`transparent`',
      '`currentColor`',
      'system colors',
    ],
  ],
  [
    'styling',
    'RL-dd44',
    ['set from code', 'maker passed as an argument or held in a property', 'truly dynamic'],
  ],
  ['styling', 'RL-2d58', ['computed module name', 'set from code', 'template with a substitution']],
  ['dependencies', 'RL-4af6', ['any other name', '`pnpm.overrides`', 'root manifest']],
]

for (const [page, id, routes] of ROUTES) {
  void test(`FR-12: ${id} lists its open routes in the rule itself`, () => {
    const text = readFileSync(join(root, `docs/instructions/rules/react/${page}.md`), 'utf8')
    const rule = text.split('\n').find((line) => line.includes(`@rule ${id}`)) ?? ''
    assert.match(rule, /Open routes, left to review:/)
    assert.deepEqual(
      routes.filter((route) => !rule.includes(route)),
      [],
    )
  })
}
