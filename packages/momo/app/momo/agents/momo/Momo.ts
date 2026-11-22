import { Agent, tool, type AgentFlow } from 'baori'

import { Lesson } from '../../approvals/Lesson.js'
import { MomoInput } from '../../schemas/MomoInput.js'
import { MomoOutput } from '../../schemas/MomoOutput.js'

interface Ready {
  readonly run: boolean
}

interface Proposed {
  readonly proposals: readonly unknown[]
  readonly week: string
}

/**
 * Momo's weekly run. It asks first whether it may run and for whom, so with no licence or no switch nothing
 * is read and nothing is spent, then reads, proposes, waits for a person per proposal, carries out what was
 * approved and stores the weekly health report. It uses only tools of the baori connection.
 */
export default class Momo extends Agent {
  override readonly input = MomoInput
  override readonly output = MomoOutput

  override flow(): AgentFlow {
    return this.step(tool('baori/momo-ready'))
      .stopUnless('Momo may run', (c) => (c.momoReady as Ready).run)
      .step(tool('baori/runs-signals'))
      .step(tool('baori/runs-cases'))
      .step(tool('baori/fleet-map'))
      .step(tool('baori/lessons-propose'))
      .approval(Lesson)
      .when(
        'a proposal waits for a person',
        (c) => (c.lessonsPropose as Proposed).proposals.length > 0,
      )
      .step(tool('baori/lessons-answered'))
      .step(tool('baori/lessons-apply'))
      .step(tool('baori/lessons-ticket'))
      .step(tool('baori/report-weekly'))
      .output((c) => ({
        week: (c.lessonsPropose as Proposed).week,
        proposed: (c.lessonsPropose as Proposed).proposals.length,
        reported: true,
      }))
  }
}
