import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { themePin, themes, tokenSheet } from '../src/index.js'

const exported = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8')) as {
  exports: Record<string, unknown>
}

const fileOf = (sheet: string): string => {
  const target = exported.exports[sheet.replace('@baori/tokens', '.')]
  assert.equal(typeof target, 'string', `${sheet} is not an export of the package`)
  return readFileSync(new URL(`../${String(target)}`, import.meta.url), 'utf8')
}

void test('AC-50: each theme pin names a stylesheet the package exports and the selectors in it', () => {
  assert.match(fileOf(tokenSheet), /:root/)
  for (const theme of themes) {
    const pin = themePin(theme)
    const css = fileOf(pin.sheet)
    assert.ok(
      css.includes(`:root[${pin.attribute}='${pin.value}']`),
      `${theme} has no root attribute`,
    )
    assert.ok(css.includes(`.${pin.className}`), `${theme} has no class`)
    assert.ok(css.includes(`color-scheme: ${theme}`), `${theme} does not pin its color-scheme`)
  }
})
