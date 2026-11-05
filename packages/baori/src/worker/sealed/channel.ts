/** The IPC channel, kept out of project code's reach. */
export interface SealedChannel {
  readonly send: (message: unknown) => void
  readonly onMessage: (receive: (message: unknown) => void) => void
}

type Work = (...args: unknown[]) => void
type Tick = (work: Work, ...args: unknown[]) => void
type Read = (this: unknown, buffer: unknown) => unknown
type RawSend = (...args: unknown[]) => unknown

interface Pipe {
  onread: Read
}

function handleSymbol(): symbol {
  const found = Object.getOwnPropertySymbols(process).find(
    (symbol) => symbol.description === 'kChannelHandle',
  )
  if (found === undefined) throw new Error('this Node keeps no channel handle on process')
  return found
}

function hearingTick(tick: Tick, receive: (message: unknown) => void): Tick {
  return (work, ...args) => {
    if (args[0] === 'message') tick(receive, args[1])
    else tick(work, ...args)
  }
}

function shownOnlyWhile(reading: () => boolean, name: string): void {
  let current: unknown = Reflect.get(process, name)
  Object.defineProperty(process, name, {
    configurable: true,
    enumerable: false,
    get: () => (reading() ? current : undefined),
    set: (value: unknown) => {
      current = value
    },
  })
}

function fixedOutside(reading: () => boolean, name: string): void {
  let current: unknown = Reflect.get(process, name)
  Object.defineProperty(process, name, {
    configurable: false,
    enumerable: true,
    get: () => current,
    set: (value: unknown) => {
      if (reading()) current = value
    },
  })
}

/**
 * Hears each message at the read, ahead of the listeners on process. Node's own read needs the
 * channel and disconnect when the channel closes, so they show only during that read. A tool that
 * hooks process.nextTick still hears the read and sees them, so this keeps out code that looks, not
 * hostile code. Node's send refuses once connected is false, so only that read may set it.
 */
function tappedRead(pipe: Pipe, receive: (message: unknown) => void): Read {
  let reading = false
  const read: Read = Reflect.get(pipe, 'onread')
  for (const name of ['channel', 'disconnect', '_disconnect']) {
    shownOnlyWhile(() => reading, name)
  }
  fixedOutside(() => reading, 'connected')
  return function onread(this: unknown, buffer: unknown): unknown {
    const tick: Tick = Reflect.get(process, 'nextTick')
    Reflect.set(process, 'nextTick', hearingTick(tick, receive))
    reading = true
    try {
      return read.call(this, buffer)
    } finally {
      Reflect.set(process, 'nextTick', tick)
      reading = false
    }
  }
}

/**
 * Takes the IPC channel off process before any project code loads, so a tool finds no process.send,
 * no process.channel, no process.disconnect and no message listener. Node's own read and write still
 * work through what is kept here. If a Node release moves any of this, the handle, _send and onread
 * throw here, and a read that no longer hears the start stops startWorker at its deadline.
 */
export function captureChannel(): SealedChannel {
  const symbol = handleSymbol()
  const pipe = Reflect.get(process, symbol) as Pipe
  const rawSend = Reflect.get(process, '_send') as RawSend
  let heard: (message: unknown) => void = () => undefined
  const tapped = tappedRead(pipe, (message) => {
    heard(message)
  })
  Reflect.set(pipe, 'onread', tapped)
  Reflect.deleteProperty(process, 'send')
  Reflect.deleteProperty(process, '_send')
  Reflect.deleteProperty(process, symbol)
  return {
    send: (message) => {
      if (process.connected) rawSend.call(process, message, undefined, undefined, () => undefined)
    },
    onMessage: (receive) => {
      heard = receive
    },
  }
}
