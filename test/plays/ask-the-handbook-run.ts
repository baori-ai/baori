import { stopLeftovers, type Dev } from '../cli-harness.js'
import { handbookCopy, plant, playHandbook } from './ask-the-handbook.js'
import { libraryCopy, type Library } from './ask-the-handbook-library.js'
import type { ExampleCopy } from '../connectors/example-copies.js'

/** What a play gets: the running dev, and the copy to change its library. */
export interface Playing {
  readonly dev: Dev
  readonly change: (library: Library) => void
}

/** Plays a test on a fresh copy of the example, then stops dev and drops the copy, whatever the test did. */
export async function playing(
  test: (playing: Playing) => Promise<void>,
  options: { library?: Library; withdrawn?: boolean; sample?: boolean; planted?: boolean } = {},
): Promise<void> {
  const copy: ExampleCopy & { change?: (library: Library) => void } =
    options.sample === true ? handbookCopy() : libraryCopy(options.library, options.withdrawn)
  if (options.planted === true) plant(copy.root)
  const dev = await playHandbook(copy.root)
  try {
    await test({ dev, change: copy.change ?? (() => undefined) })
  } finally {
    process.kill(-(dev.child.pid ?? 0), 'SIGINT')
    await dev.ended
    stopLeftovers()
    copy.drop()
  }
}
