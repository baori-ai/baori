import { z } from 'zod'

import { Agent, type AgentFlow, AiStep, type ModelMode } from '../../../../../src/index.js'

const quiet = z.object({ note: z.string().meta({ dataClass: 'internal' }) })
const open = z.object({ note: z.string() })

function guessing(mode: ModelMode | undefined, output: typeof quiet | typeof open): typeof AiStep {
  return class Guess extends AiStep {
    override readonly output = output
    override readonly mode = mode
  }
}

const Callback = guessing('callback', quiet)
const OpenCallbackStep = guessing('callback', open)
const BatchStep = guessing('batch', quiet)
const NoModeStep = guessing(undefined, quiet)
const OpenLiveStep = guessing('live', open)

/** The agent shape every mode case shares. */
class Asking extends Agent {
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ guess: z.string() })
}

/** A quiet step that asks for callback. */
export class QuietCallback extends Asking {
  override flow(): AgentFlow {
    return this.step(Callback)
  }
}

/** A public step that asks for callback, which would break its live answer. */
export class OpenCallback extends Asking {
  override flow(): AgentFlow {
    return this.step(OpenCallbackStep)
  }
}

/** A step that asks for batch, not built yet. */
export class Batched extends Asking {
  override flow(): AgentFlow {
    return this.step(BatchStep)
  }
}

/** A step that names no mode. */
export class NoMode extends Asking {
  override flow(): AgentFlow {
    return this.step(NoModeStep)
  }
}

/** A public step that asks for live. */
export class OpenLive extends Asking {
  override flow(): AgentFlow {
    return this.step(OpenLiveStep)
  }
}
