import { checkValue, explain } from '@baori/contract'

import { finding, rules, type Checked, type Finding } from './checks-shape.js'

/**
 * The rule "event sample does not fit its shape": every event a package's webhook block declares has
 * a sample under the events export of its fake, and the shape it declares accepts that sample.
 */
export function eventFindings(pack: Checked, fake: { readonly events?: unknown }): Finding[] {
  const emits = pack.block.webhook?.events?.emits ?? {}
  const samples = (
    typeof fake.events === 'object' && fake.events !== null ? fake.events : {}
  ) as Record<string, unknown>
  const found: Finding[] = []
  for (const [event, shape] of Object.entries(emits)) {
    const about = { name: pack.name }
    if (!Object.hasOwn(samples, event)) {
      found.push(
        finding(
          rules.events,
          about,
          `its fake has no sample of the event ${event}. Add one to its events export.`,
        ),
      )
      continue
    }
    const checked = checkValue(shape, samples[event])
    if (!checked.ok) {
      found.push(
        finding(
          rules.events,
          about,
          `the sample of the event ${event} does not fit its shape: ${explain(checked.problems)}.`,
        ),
      )
    }
  }
  return found
}
