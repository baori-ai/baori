const user = { accountId: '5b10ac8d82e05b22cc7d4ef5', displayName: 'Sam Example' }
const issue = {
  id: '10007',
  key: 'PROJ-7',
  fields: { summary: 'Refund page shows the wrong total', status: { name: 'To Do' } },
}

const notice = (webhookEvent, timestamp, more) => ({
  timestamp,
  webhookEvent,
  user,
  issue,
  ...more,
})

export const events = {
  'jira:issue_created': notice('jira:issue_created', 1794700000000, {
    issue_event_type_name: 'issue_created',
  }),
  'jira:issue_updated': notice('jira:issue_updated', 1794700060000, {
    issue_event_type_name: 'issue_generic',
    changelog: {
      id: '10400',
      items: [{ field: 'status', fromString: 'To Do', toString: 'In Progress' }],
    },
  }),
  comment_created: notice('comment_created', 1794700120000, {
    comment: { id: '10100', author: user, body: 'The total is fixed in the next release.' },
  }),
}
