import { AI } from '../../../../../src/testing/index.js'
import { SortTicket } from '../tools/steps.js'

AI.fake(SortTicket, (input: { subject?: string }) => ({
  kind: `from ${input.subject ?? 'nobody'}`,
}))
