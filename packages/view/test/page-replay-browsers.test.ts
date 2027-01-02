import { after, before, test } from 'node:test'

import { webkit, type Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { replaysByClick, replaysByKey } from './story/replay-support.js'
import { openBrowser } from './walk-support.js'

const opened = new Map<string, Browser>()
const browserOf = (name: string): Browser => {
  const browser = opened.get(name)
  if (browser === undefined) throw new Error(`${name} is not open`)
  return browser
}

before(async () => {
  requireFreshBundle()
  opened.set('Chrome', await openBrowser())
  opened.set('WebKit', await webkit.launch())
})

after(async () => {
  for (const browser of opened.values()) await browser.close()
})

for (const name of ['Chrome', 'WebKit']) {
  void test(`AC-45: in ${name} a click on Replay replays the story that ended`, async () => {
    await replaysByClick(browserOf(name))
  })

  for (const key of ['Enter', 'Space'] as const) {
    void test(`AC-45: in ${name} Tab and ${key} replay the story that ended`, async () => {
      await replaysByKey(browserOf(name), key)
    })
  }
}
