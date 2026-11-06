import { test } from 'node:test'

import { assertJudged, inSrc } from './react-rule-harness.js'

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
    ),
    inSrc('tokens.css', 'Box.tsx', 'Anchor.tsx', 'selector.css', 'Clip.tsx'),
  )
})

void test('AC-8: the style script passes transform alone and nothing else', () => {
  assertJudged(
    STYLE,
    inSrc('Painted.tsx', 'Beside.tsx', 'Variable.tsx', 'Spread.tsx', 'Computed.tsx'),
    inSrc('Moved.tsx', 'Short.tsx', 'None.tsx'),
  )
})

void test('AC-11: the component script flags two components and a wrong file name', () => {
  assertJudged(
    COMPONENT,
    inSrc('Two.tsx', 'Misnamed.tsx', 'TwoMemo.tsx'),
    inSrc('Step.tsx', 'Helper.tsx', 'Memo.tsx', 'Wrapped.tsx', 'Step.test.tsx', 'plain.tsx'),
  )
})
