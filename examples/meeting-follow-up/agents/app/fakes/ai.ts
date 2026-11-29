import { AI } from 'baori/testing'

import { DraftFollowUp } from '../meetings/steps/DraftFollowUp.js'

AI.fake(DraftFollowUp, ({ notes, attendees }) => ({
  message: {
    subject: 'Follow-up on our meeting',
    body: {
      contentType: 'Text' as const,
      content: notes,
    },
    toRecipients: attendees.map((address) => ({ emailAddress: { address } })),
  },
  meeting: 'Next meeting',
}))
