import { test } from 'node:test'

import { assertJudged, inSrc } from './rule-support/react-rule-harness.js'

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
