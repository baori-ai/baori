import type { Entries } from '@baori/contract'

import { entriesText } from '../../compile/entries/compile-entries.js'
import type { Built } from '../build/build-project.js'

/**
 * The ways in of a guard that runs cases: one local route for each agent, with no rate limit, in place of the
 * project's own. So an agent that only a schedule or a webhook starts can be tested, many cases are never turned
 * away as too many calls, and no schedule goes off while they run.
 */
export function testEntries({ entries, plans }: Pick<Built, 'entries' | 'plans'>): string {
  const routes: Entries['routes'] = plans.map(({ agent }) => ({
    kind: 'http',
    address: `/case-tests/${agent}`,
    agent,
    file: 'entries/case-tests',
    auth: { kind: 'none' },
    public: true,
  }))
  return entriesText({ ...entries, routes })
}
