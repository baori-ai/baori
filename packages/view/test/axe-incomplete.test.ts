import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const STRIPES =
  'background-image: linear-gradient(90deg, #fff 50%, #000 50%); color: #777; padding: 1rem'

const planted = async (body: string): Promise<Page> => {
  const page = await browser.newPage()
  await page.setContent(
    `<!doctype html><html lang="en"><head><title>Planted</title></head><body><main><h1>Planted</h1>${body}</main></body></html>`,
  )
  return page
}

const drawing = (
  kind: string,
): string => `<svg class="${kind}" role="group" aria-label="A drawing" width="300" height="80">
  <foreignObject width="300" height="80"><p style="${STRIPES}">Inside the drawing</p></foreignObject>
</svg>`

const DIAGRAM = drawing('diagram')

void test('AC-60: axe-runs-outside-diagram-svg, a contrast result axe cannot judge outside the diagram SVG fails the check', async () => {
  const page = await planted(`<p style="${STRIPES}">Outside the diagram</p>`)
  try {
    const found = await axeViolations(page)
    assert.deepEqual(
      found.map(({ id }) => id),
      ['color-contrast'],
    )
    assert.match(found[0]?.help ?? '', /^Needs review: /u)
  } finally {
    await page.close()
  }
})

void test('AC-60: TD-01M77TS1A72 closed, the same result inside the diagram SVG alone is left out with its reason', async () => {
  const page = await planted(DIAGRAM)
  try {
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await page.close()
  }
})

void test('AC-60: a page with the diagram SVG and the same result outside it still fails the check', async () => {
  const page = await planted(`${DIAGRAM}<p style="${STRIPES}">Outside the diagram</p>`)
  try {
    assert.deepEqual(
      (await axeViolations(page)).map(({ id }) => id),
      ['color-contrast'],
    )
  } finally {
    await page.close()
  }
})

void test('AC-60: the same drawing that is not the diagram SVG is judged and fails the check', async () => {
  const page = await planted(drawing('chart'))
  try {
    assert.deepEqual(
      (await axeViolations(page)).map(({ id }) => id),
      ['color-contrast'],
    )
  } finally {
    await page.close()
  }
})
