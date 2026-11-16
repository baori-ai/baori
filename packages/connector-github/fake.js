export { events } from './events.js'

const at = '2026-11-02T09:00:00Z'
const home = 'octo-example/widgets'

const person = (login) => ({ login })

const issue = ([number, title, body, state, login, labels]) => ({
  number,
  title,
  body,
  state,
  html_url: `https://github.com/${home}/issues/${number}`,
  user: person(login),
  labels: labels.map((name) => ({ name })),
  comments: 0,
  created_at: at,
  updated_at: at,
})

const issues = [
  issue([
    7,
    'The checkout button does nothing',
    'Steps: open the cart and press Checkout. Nothing happens.',
    'open',
    'sam-example',
    ['bug'],
  ]),
  issue([8, 'Add a dark theme', 'Please add a dark theme to the shop.', 'open', 'kim-example', []]),
  issue([9, 'Typo on the about page', 'It says Abuot.', 'closed', 'sam-example', ['docs']]),
]

const pulls = [
  {
    number: 12,
    title: 'Fix the checkout button',
    body: 'Makes the checkout button work again.',
    state: 'open',
    html_url: `https://github.com/${home}/pull/12`,
    user: person('robin-example'),
    draft: false,
    merged: false,
    mergeable: true,
    head: { ref: 'fix-checkout' },
    base: { ref: 'main' },
    created_at: at,
    updated_at: at,
  },
]

const comments = [{ issue: 7, body: 'I can reproduce this on mobile.', login: 'kim-example' }]

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const repository = (input = {}) => {
  ensure(`${input.owner}/${input.repo}` === home, '404 Not Found: no such repository')
}

const numbered = (list, number, kind) => {
  const one = list.find((item) => item.number === Number(number))
  ensure(one !== undefined, `404 Not Found: no ${kind} with this number`)
  return one
}

const asIssue = (pull) => ({
  ...issue([pull.number, pull.title, pull.body, pull.state, pull.user.login, []]),
  html_url: pull.html_url,
  pull_request: { url: `https://api.github.com/repos/${home}/pulls/${pull.number}` },
})

const counted = (one) => ({
  ...one,
  comments: comments.filter((comment) => comment.issue === one.number).length,
})

const kinds = { issue: issues, 'pull-request': pulls.map(asIssue) }

const filters = {
  state: (one) => [one.state],
  label: (one) => one.labels.map(({ name }) => name),
  author: (one) => [one.user.login],
}

function matches(one, input) {
  const words = [input.words].filter(Boolean).join(' ').toLowerCase().split(' ').filter(Boolean)
  const text = `${one.title} ${one.body}`.toLowerCase()
  const given = Object.entries(filters).filter(([name]) => input[name] !== undefined)
  return (
    given.every(([name, read]) => read(one).includes(input[name])) &&
    words.every((word) => text.includes(word))
  )
}

function search(input = {}) {
  const all = kinds[input.type]
  ensure(all !== undefined, '422 Validation Failed: name is:issue or is:pull-request')
  const found = all.map(counted).filter((one) => matches(one, input))
  const { per_page: size, page } = { per_page: 10, page: 1, ...input }
  const start = (Number(page) - 1) * Number(size)
  return {
    total_count: found.length,
    incomplete_results: false,
    items: found.slice(start, start + Number(size)),
  }
}

let made = 0

export default {
  'get-issue': (input) => {
    repository(input)
    return counted(numbered(issues, input.issue_number, 'issue'))
  },
  'get-pull-request': (input) => {
    repository(input)
    return numbered(pulls, input.pull_number, 'pull request')
  },
  'search-issues': search,
  'add-comment': (input) => {
    repository(input)
    const number = Number(input.issue_number)
    ensure(
      [...issues, ...pulls].some((one) => one.number === number),
      '404 Not Found: no issue or pull request with this number',
    )
    made += 1
    return {
      id: 5000 + made,
      body: input.body,
      html_url: `https://github.com/${home}/issues/${number}#issuecomment-${5000 + made}`,
      user: person('baori-example'),
      created_at: at,
    }
  },
  'create-issue': (input) => {
    repository(input)
    made += 1
    const { title, body, labels } = { body: null, labels: [], ...input }
    return issue([100 + made, title, body, 'open', 'baori-example', labels])
  },
}
