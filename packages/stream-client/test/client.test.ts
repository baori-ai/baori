import assert from 'node:assert/strict'
import { mock, test } from 'node:test'

import { StreamClient } from '../src/client.ts'
import { parser } from '../src/sse.ts'
import type { Driver, Sink, StreamEvent } from '../src/types.ts'

function capture(): { driver: Driver; sinks: Sink[]; opened: number[] } {
  const sinks: Sink[] = []
  const opened: number[] = []
  const driver: Driver = {
    name: 'capture',
    idleLimitMs: 60_000,
    open: (from, sink) => {
      opened.push(from)
      sinks.push(sink)
      return { close: () => undefined }
    },
  }
  return { driver, sinks, opened }
}

void test('a client resumes from the seq it is given, on the system timers, and stops for good', () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const { driver, sinks, opened } = capture()
  const shown: StreamEvent[] = []
  const client = new StreamClient({
    driver,
    from: 7,
    onEvent: (e) => shown.push(e),
    reconnectMs: 1,
  })
  client.start()
  sinks[0]?.event({ run: 'r', seq: 7, type: 'STEP_FINISHED', body: {} })
  sinks[0]?.text({})
  sinks[0]?.closed()
  mock.timers.tick(20)
  assert.deepEqual(opened, [7, 8])
  client.stop()
  sinks[1]?.closed()
  client.start()
  assert.deepEqual(opened, [7, 8])
  assert.equal(shown.length, 1)
  mock.timers.reset()
})

void test('a frame with neither data nor a comment is passed over', () => {
  const shown: unknown[] = []
  const line = parser(
    {
      event: (e) => shown.push(e),
      text: () => undefined,
      heartbeat: () => undefined,
      closed: () => undefined,
    },
    'r',
  )
  ;['id: 4', '', 'retry: 10', '', 'data: {}', ''].forEach(line)
  assert.deepEqual(shown, [])
})
