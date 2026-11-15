import { AI } from 'baori/testing'

import { DraftFollowUp } from '../sales/steps/DraftFollowUp.js'

AI.fake(DraftFollowUp, ({ name }) => ({
  subject: 'Thanks for getting in touch',
  text: `Hi ${name}, thanks for your message. We would be glad to help; shall we set up a short call this week?`,
}))
