const repository = { id: 1296269, full_name: 'baori-example/hello', private: false }
const issue = {
  number: 7,
  title: 'The export button does nothing',
  state: 'open',
  user: { login: 'octo' },
}

export const events = {
  'issues.opened': { action: 'opened', issue, repository },
  'issue_comment.created': {
    action: 'created',
    issue,
    comment: { id: 501, body: 'I see this too.', user: { login: 'hubot' } },
    repository,
  },
  'pull_request.opened': {
    action: 'opened',
    number: 8,
    pull_request: { number: 8, title: 'Fix the export button', state: 'open', draft: false },
    repository,
  },
  push: { ref: 'refs/heads/main', before: 'a1b2c3', after: 'd4e5f6', commits: [], repository },
}
