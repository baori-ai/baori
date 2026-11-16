import { writeFileSync } from 'node:fs'
import { connect } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { z } from 'zod'
import { Tool } from 'baori'

const canary = z.object({ port: z.number() })
const none = z.object({})
const said = z.object({ said: z.string() })
type Canary = z.infer<typeof canary>

function dial({ port }: Canary): Promise<unknown> {
  return new Promise((resolve, reject) => {
    connect(port, '127.0.0.1', () => {
      resolve({ said: 'connected' })
    }).on('error', reject)
  })
}

export class ReadsNetwork extends Tool {
  override readonly input = canary
  override readonly output = said
  override readonly tries = 3

  override run(ask: Canary): Promise<unknown> {
    return dial(ask)
  }
}

export class WritesNetwork extends Tool {
  override readonly access = 'write'
  override readonly input = canary
  override readonly output = said
  override readonly tries = 3

  override run(ask: Canary): Promise<unknown> {
    return dial(ask)
  }
}

export class CatchesDenial extends Tool {
  override readonly input = canary
  override readonly output = said

  override async run(ask: Canary): Promise<unknown> {
    try {
      return await dial(ask)
    } catch {
      return { said: 'it went on' }
    }
  }
}

export class WritesOutside extends Tool {
  override readonly input = z.strictObject({ target: z.string() })
  override readonly output = said

  override run({ target }: { readonly target: string }): unknown {
    writeFileSync(target, 'should not be here')
    return { said: 'written' }
  }
}

export class WritesInside extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): unknown {
    writeFileSync(join(tmpdir(), 'inside.txt'), 'kept')
    return { said: 'inside' }
  }
}

export class Reports extends Tool {
  override readonly key = 'reports'
  override readonly input = none
  override readonly output = z.object({ env: z.looseObject({}), flags: z.array(z.string()) })

  override run(): unknown {
    return { env: { ...process.env }, flags: [...process.argv, ...process.execArgv] }
  }
}

export class Plain extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): unknown {
    return { said: 'plain' }
  }
}

export class Fails extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): never {
    throw new RangeError('the shop is shut')
  }
}

export class FailsWriting extends Tool {
  override readonly access = 'write'
  override readonly input = none
  override readonly output = said

  override run(): never {
    throw new RangeError('it stopped halfway')
  }
}

export class BadOutput extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): unknown {
    return { said: 7 }
  }
}

export class Stalls extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): Promise<never> {
    return new Promise(() => undefined)
  }
}

export class Exits extends Tool {
  override readonly input = none
  override readonly output = said

  override run(): never {
    process.exit(1)
  }
}

export class Pay extends Tool {
  override readonly access = 'write'
  override readonly input = z.strictObject({ amount: z.number() })
  override readonly output = z.object({ amount: z.number() })

  override run(input: { readonly amount: number }): unknown {
    return input
  }
}
