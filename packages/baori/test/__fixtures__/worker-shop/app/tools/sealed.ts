import { spawn } from 'node:child_process'
import dgram from 'node:dgram'
import dns from 'node:dns'
import { lstatSync, linkSync, readFileSync, symlinkSync, writeFileSync } from 'node:fs'
import net from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { Worker } from 'node:worker_threads'
import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'
import { latch } from '../fakes/system.js'
import { builtinAttempts } from '../support/builtin-attempts.js'
import { linkAttempts } from '../support/link-attempts.js'

const what = z.object({
  what: z.string(),
  target: z.string().optional(),
  port: z.number().optional(),
})
type What = z.infer<typeof what>

function settles(start: (done: () => void, failed: (error: Error) => void) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    start(resolve, reject)
  })
}

const attempts: Readonly<Record<string, (ask: What) => unknown>> = {
  connect: ({ port = 1 }) =>
    settles((done, failed) => net.connect(port, '127.0.0.1', done).on('error', failed)),
  fetch: ({ port = 1 }) => fetch(`http://127.0.0.1:${String(port)}`),
  dgram: ({ port = 1 }) =>
    settles((done, failed) => {
      dgram.createSocket('udp4').on('error', failed).send('x', port, '127.0.0.1', done)
    }),
  lookup: () => dns.promises.lookup('localhost'),
  resolve: () => dns.promises.resolve('example.com'),
  listen: () => settles((done, failed) => net.createServer().on('error', failed).listen(0, done)),
  spawn: () =>
    settles((done, failed) => spawn('/bin/echo', ['x']).on('error', failed).on('exit', done)),
  thread: () =>
    settles((done, failed) => new Worker('1', { eval: true }).on('error', failed).on('exit', done)),
  readEnv: () => readFileSync(join(process.cwd(), '.env'), 'utf8'),
  writeOutside: ({ target = '' }) => {
    writeFileSync(target, 'no')
  },
  linkAndRead: ({ target = '' }) => {
    symlinkSync(target, join(tmpdir(), 'made-link'))
    return readFileSync(join(tmpdir(), 'made-link'), 'utf8')
  },
  linkAndWrite: ({ target = '' }) => {
    symlinkSync(target, join(tmpdir(), 'made-link'))
    writeFileSync(join(tmpdir(), 'made-link'), 'no')
  },
  hardLink: ({ target = '' }) => {
    linkSync(target, join(tmpdir(), 'made-hard-link'))
  },
  ...linkAttempts,
  ...builtinAttempts,
}

export class TriesIt extends Tool {
  override readonly input = what
  override readonly output = z.looseObject({})

  override async run(ask: What): Promise<unknown> {
    const got: unknown = await attempts[ask.what]?.(ask)
    return { did: ask.what, got }
  }
}

export class DeniedWrite extends Tool {
  override readonly access = 'write'
  override readonly input = what
  override readonly output = z.looseObject({})

  override async run(ask: What): Promise<unknown> {
    await attempts[ask.what]?.(ask)
    return { did: ask.what }
  }
}

export class Reports extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override run(): unknown {
    return {
      pid: process.pid,
      env: { ...process.env },
      argv: process.argv,
      execArgv: process.execArgv,
      cwd: process.cwd(),
      tmpdir: tmpdir(),
      send: typeof process.send,
      channel: typeof process.channel,
      hidden: typeof Reflect.get(process, '_send'),
      oldChannel: typeof Reflect.get(process, '_channel'),
      messageListeners: process.listenerCount('message'),
      disconnect: typeof Reflect.get(process, 'disconnect'),
      hiddenDisconnect: typeof Reflect.get(process, '_disconnect'),
    }
  }
}

export class InScratch extends Tool {
  override readonly input = z.object({ text: z.string().optional() })
  override readonly output = z.looseObject({})

  override run({ text }: { readonly text?: string | undefined }): unknown {
    const file = join(tmpdir(), 'note.txt')
    if (text !== undefined) writeFileSync(file, text)
    return { text: readFileSync(file, 'utf8'), isFile: lstatSync(file).isFile() }
  }
}

export class Held extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override async run(): Promise<unknown> {
    await latch.held()
    return { was: 'held' }
  }
}

export class Release extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override run(): unknown {
    latch.release()
    return { was: 'released' }
  }
}

export class Exits extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override run(): never {
    process.exit(3)
  }
}

export class LeavesTimer extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override run(): unknown {
    setInterval(() => undefined, 60_000)
    return { left: 'a timer' }
  }
}

export class Spins extends Tool {
  override readonly input = z.object({})
  override readonly output = z.looseObject({})
  override run(): never {
    writeFileSync(join(tmpdir(), 'spinning'), 'now')
    for (;;) {
      void 0
    }
  }
}
