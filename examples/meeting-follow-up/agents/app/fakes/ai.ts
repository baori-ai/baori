import { AI } from 'baori/testing'

import { DraftFollowUp } from '../meetings/steps/DraftFollowUp.js'

AI.fake(DraftFollowUp, ({ attendees }) => ({
  message: {
    subject: 'Follow-up on our meeting',
    body: {
      contentType: 'Text' as const,
      content: 'Thanks for your time today. The notes and next steps are below.',
    },
    toRecipients: attendees.map((address) => ({ emailAddress: { address } })),
  },
  meeting: 'Next meeting',
}))
