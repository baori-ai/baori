import { unknownTarget } from '../errors/flow.js'
import type { Otherwise } from './nodes.js'

function viaFor(target: string): Readonly<Record<string, string>> {
  if (target.startsWith('#')) return { slack: target }
  if (target.includes('@')) return { email: target }
  throw unknownTarget(target)
}

/** What the agent does when a step fails and nothing on its line catches it. */
export class OnFailed<F> {
  private readonly done: (action: Otherwise) => F

  constructor(done: (action: Otherwise) => F) {
    this.done = done
  }

  /** Alerts a channel; the driver comes from the target's shape. */
  alert(target: string): F {
    return this.done({ action: 'alert', via: viaFor(target) })
  }

  /** Hands the run to a team. */
  handOver(team: string): F {
    return this.done({ action: 'handover', to: team })
  }

  /** Stops the run, with a reason. */
  stop(reason: string): F {
    return this.done({ action: 'stop', reason })
  }
}
