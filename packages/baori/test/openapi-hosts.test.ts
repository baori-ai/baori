import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { hostNotices, withSpecHosts } from '../src/connectors/openapi/hosts.js'
import { serverHosts } from '../src/connectors/openapi/servers.js'
import { readSpec } from '../src/connectors/openapi/read-spec.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { deskProject, specOf } from './connectors/desk-support.js'

const servers = (...urls: unknown[]): string =>
  specOf({}, { servers: urls.map((url) => (typeof url === 'string' ? { url } : url)) })

const desk = (hosts?: string[]): Connections => ({
  format: 1,
  connections: {
    desk: {
      driver: 'openapi',
      settings: { spec: 'specs/desk.json' },
      env: [],
      ...(hosts === undefined ? {} : { hosts }),
    },
    shop: { driver: 'http', settings: {}, env: [], hosts: ['api.shop.example'] },
  },
})

void test('AC-40: the usable server host and the hosts line are allowed for that connection only, and the build says what gives no host', async () => {
  const spec = servers('https://api.desk.example/v1', 'https://{region}.desk.example/v1')
  const project = deskProject(`, hosts: ['files.desk.example']`, spec)
  try {
    const { code, err } = await project.build()
    assert.equal(code, 0, err)
    const compiled = JSON.parse(project.file('.baori/connections.json')) as Connections
    assert.deepEqual(compiled.connections.desk?.hosts, ['api.desk.example', 'files.desk.example'])
    assert.equal(
      err,
      'desk: the server address "https://{region}.desk.example/v1" in specs/desk.json gives no ' +
        'host, because it holds a variable. The hosts of desk come from its hosts line in ' +
        'config/connections.ts.',
    )
  } finally {
    project.drop()
  }
})

void test('a server address that is relative, by number, local or not https gives no host', () =>
  within(
    {
      'specs/desk.json': servers(
        ...['/v1', 'https://203.0.113.7/v1', 'https://[2001:db8::1]/', 'https://localhost:8443'],
        ...['http://api.desk.example', 'https://dev.localhost', 'https://API.Desk.example./v2'],
        ...['https://api.desk.example', 7, {}],
      ),
    },
    async (root) => {
      await Promise.resolve()
      const found = serverHosts(readSpec(root, 'desk', 'specs/desk.json'))
      assert.deepEqual(found.hosts, ['api.desk.example'])
      assert.deepEqual(
        found.unusable.map(([, why]) => why),
        [
          'it is a relative address',
          ...Array.from({ length: 3 }, () => 'it is an address by number or localhost'),
          'it is not an https address',
          'it is an address by number or localhost',
        ],
      )
      assert.equal(hostNotices(root, desk()).length, 6)
      assert.deepEqual(withSpecHosts(root, desk()).connections.desk?.hosts, ['api.desk.example'])
      assert.deepEqual(withSpecHosts(root, desk()).connections.shop?.hosts, ['api.shop.example'])
    },
  ))

void test('a description with no usable server takes its hosts from the hosts line, and with no line stops the build', () =>
  within({ 'specs/desk.json': servers('/v1') }, async (root) => {
    const listed = withSpecHosts(root, desk(['files.desk.example']))
    assert.deepEqual(listed.connections.desk?.hosts, ['files.desk.example'])
    const message = await refuses(
      Promise.resolve().then(() => withSpecHosts(root, desk())),
      'connector-spec-no-hosts',
    )
    assert.equal(
      message,
      'Connection desk may reach no host: its API description names no server with a usable ' +
        `https address, and it has no hosts line. Add hosts: ['api.example.com'] to it in ` +
        'config/connections.ts, the only hosts it may reach.',
    )
    const none = { format: 1 as const, connections: {} }
    assert.equal(withSpecHosts(root, none), none)
  }))

void test('the compiled config of a project carries the hosts of its description', async () => {
  const project = deskProject()
  try {
    const { connections } = await runConfig(project.root)
    assert.deepEqual(connections.connections.desk?.hosts, ['api.desk.example'])
  } finally {
    project.drop()
  }
})
