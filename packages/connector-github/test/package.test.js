import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))
const readme = readFileSync(join(folder, 'README.md'), 'utf8')

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const fieldsOf = (schema) =>
  Object.entries(schema?.properties ?? {}).flatMap(([name, inner]) => [
    name,
    ...fieldsOf(inner),
    ...fieldsOf(inner.items),
  ])

const inputOf = (operation) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fieldsOf(schema)),
]

const namedBy = (operation) => [
  ...inputOf(operation),
  ...Object.values(operation.responses).flatMap(({ content }) =>
    fieldsOf(content['application/json'].schema),
  ),
]

const parameter = (id, name) => operationOf(id).parameters.find((one) => one.name === name)

void test('AC-15: the hosts are api.github.com and github.com and the one scope repo is declared as what it grants', () => {
  assert.deepEqual(connector.hosts, ['api.github.com', 'github.com'])
  assert.deepEqual(connector.scopes, ['repo'])
  assert.deepEqual(connector.signIn.scopes, ['repo'])
  assert.deepEqual(connector.env, [
    'GITHUB_CLIENT_ID',
    'GITHUB_CLIENT_SECRET',
    'GITHUB_WEBHOOK_SECRET',
  ])
  for (const words of ['full access to public and private repositories', 'public_repo']) {
    assert.ok(readme.includes(words), words)
  }
})

void test('AC-15: each of the five tools is read or write, and no tool merges or administers a repository', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [name, tool.access])
  assert.deepEqual(declared, [
    ['get-issue', 'read'],
    ['get-pull-request', 'read'],
    ['search-issues', 'read'],
    ['add-comment', 'write'],
    ['create-issue', 'write'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.deepEqual(tool.scopes, ['repo'])
    if (tool.access === 'write') assert.deepEqual(tool.idempotency, { accepted: false })
  }
  assert.doesNotMatch(Object.keys(spec.paths).join(' '), /merge|hooks|collaborators|settings/u)
})

void test('AC-15: issue and pull numbers are numeric and owner and repo match their patterns', () => {
  for (const [id, field] of [
    ['getIssue', 'issue_number'],
    ['getPullRequest', 'pull_number'],
    ['addComment', 'issue_number'],
  ]) {
    assert.equal(parameter(id, field).schema.type, 'integer', id)
    const owner = new RegExp(parameter(id, 'owner').schema.pattern, 'u')
    const repo = new RegExp(parameter(id, 'repo').schema.pattern, 'u')
    assert.ok(owner.test('octo-example') && repo.test('widgets.js'), id)
    for (const bad of ['a/b', '-x', 'a b', '']) assert.equal(owner.test(bad), false, bad)
    for (const bad of ['a/b', 'a b', '?x', '']) assert.equal(repo.test(bad), false, bad)
  }
  const listed = new RegExp(connector.allowList.pattern, 'u')
  assert.ok(listed.test('octo-example/widgets'))
  for (const bad of ['octo-example', 'a/b/c', 'a /b']) assert.equal(listed.test(bad), false, bad)
})

void test('AC-15: every field of every tool carries a data class, and titles, bodies and logins are personal', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields).sort(), named, name)
  }
  for (const tool of Object.values(connector.tools)) {
    for (const field of ['title', 'body', 'login']) {
      if (field in tool.fields) assert.equal(tool.fields[field], 'personal', field)
    }
  }
})

void test('AC-15 AC-17: search takes no query syntax, and the guard composes repo: terms and an is: qualifier', () => {
  const input = inputOf(operationOf('searchIssues'))
  for (const raw of ['q', 'query']) assert.ok(!input.includes(raw), raw)
  assert.deepEqual(connector.tools['search-issues'].compose, {
    param: 'q',
    terms: { type: 'is:', state: 'state:', label: 'label:', author: 'author:', words: '' },
  })
  assert.deepEqual(parameter('searchIssues', 'type').schema.enum, ['issue', 'pull-request'])
  assert.equal(parameter('searchIssues', 'type').required, true)
  const words = new RegExp(parameter('searchIssues', 'words').schema.pattern, 'u')
  assert.ok(words.test('checkout button'))
  for (const bad of ['repo:other/x', 'a"b', '(x', 'is:pr', 'a  b']) {
    assert.equal(words.test(bad), false, bad)
  }
  assert.deepEqual(connector.allowList, {
    setting: 'repositories',
    fields: ['owner', 'repo'],
    separator: '/',
    pattern: connector.allowList.pattern,
    term: 'repo:',
    event: 'repository.full_name',
  })
})

void test('AC-15 AC-19: the webhook block names signing github, its secret and the delivery id header', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'github',
    secret: 'GITHUB_WEBHOOK_SECRET',
    deliveryId: { header: 'X-GitHub-Delivery' },
    events: connector.webhook.events,
  })
  assert.deepEqual(connector.headers, {
    Accept: 'application/vnd.github+json',
    'X-GitHub-Api-Version': '2026-03-10',
    'User-Agent': 'baori-guard',
  })
})

void test('AC-22: the sign-in is GitHub OAuth with PKCE, comma-read scopes and the grant revoke with client basic auth', () => {
  assert.deepEqual(connector.signIn, {
    kind: 'person',
    authorize: 'https://github.com/login/oauth/authorize',
    token: 'https://github.com/login/oauth/access_token',
    revoke: 'https://api.github.com/applications/{client_id}/grant',
    revokeMethod: 'DELETE',
    revokeAuth: 'client-basic',
    grantedScope: 'comma',
    rotatesRefresh: true,
    expires: 28800,
    scopes: ['repo'],
  })
})

void test('FR-17: the README records the sources dated 15 November 2026 and the facts the package rests on', () => {
  for (const words of [
    '15 November 2026',
    'X-Hub-Signature-256',
    'X-GitHub-Delivery',
    '3 days',
    'repo,gist',
    'expire user authorization tokens',
    'https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})
