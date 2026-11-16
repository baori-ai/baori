import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

const size = z.object({ size: z.number() })
const said = z.object({ said: z.string() })
const bigAnswer = 17 * 1024 * 1024

export class Prints extends Tool {
  override readonly key = 'prints'
  override readonly input = size
  override readonly output = said

  override run({ size: bytes }: z.infer<typeof size>): Promise<unknown> {
    process.stdout.write(`sealed-pid=${String(process.pid)}\n`)
    process.stderr.write(`on-stderr-${'x'.repeat(bytes)}\n`)
    process.stdout.write('split ')
    process.stdout.write(`line ${'y'.repeat(bytes)}\n`)
    return Promise.resolve({ said: 'printed' })
  }
}

export class BigRead extends Tool {
  override readonly key = 'big'
  override readonly input = z.strictObject({})
  override readonly output = said

  override run(): Promise<unknown> {
    return Promise.resolve({ said: 'x'.repeat(bigAnswer) })
  }
}

export class BigWrite extends Tool {
  override readonly key = 'big'
  override readonly access = 'write'
  override readonly input = z.strictObject({})
  override readonly output = said

  override run(): Promise<unknown> {
    return Promise.resolve({ said: 'x'.repeat(bigAnswer) })
  }
}
