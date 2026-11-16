const actor = {
  id: 'aacdca22-6266-4c0a-ab3c-8fa70a26765c',
  type: 'user',
  name: 'Sam Example',
}

const notice = ({ type, action, createdAt, data, url }) => ({
  action,
  actor,
  createdAt,
  data,
  type,
  url,
  organizationId: 'dc844923-f9a4-40a3-825c-dea7747e57d6',
  webhookTimestamp: Date.parse(createdAt) + 400,
  webhookId: '000042e3-d123-4980-b49f-8e140eef9329',
})

export const events = {
  Issue: notice({
    type: 'Issue',
    action: 'create',
    createdAt: '2026-11-17T09:00:00.000Z',
    data: {
      id: '539068e2-ae88-4d09-bd75-22eb4a59612f',
      identifier: 'ENG-7',
      title: 'Refund page shows the wrong total',
      teamId: '72b2a2dc-6f4f-4423-9d34-24b5bd10634a',
      stateId: '5e0f3c7a-1b2d-4e8f-9a0b-1c2d3e4f5a6b',
    },
    url: 'https://linear.app/example/issue/ENG-7/refund-page-shows-the-wrong-total',
  }),
  Comment: notice({
    type: 'Comment',
    action: 'create',
    createdAt: '2026-11-17T11:00:00.000Z',
    data: {
      id: '2174add1-f7c8-44e3-bbf3-2d60b5ea8bc9',
      body: 'The total is fixed in the next release.',
      issueId: '539068e2-ae88-4d09-bd75-22eb4a59612f',
      userId: 'aacdca22-6266-4c0a-ab3c-8fa70a26765c',
    },
    url: 'https://linear.app/example/issue/ENG-7#comment-2174add1',
  }),
}
