import assert from 'node:assert/strict'
import { test } from 'node:test'

import { policySendCommand, policySendFlagsOf } from '../src/cli/policy/send-command.js'
import { ciIsSet } from '../src/cli/policy/send-ci.js'
import { runtimeOrigin } from '../src/cli/policy/send-address.js'
import { keep } from './cli-support.js'
import { bundleOf, code, noCi, runtime, scratchProject } from './egret/policy-send-support.js'

// @obligation AC-25
void test('AC-25: policy:send puts the exact payload digest on the runtime, again answers 200, and CI is refused', async () => {
  const scratch = scratchProject()
  const server = await runtime([
    [201, '{}'],
    [200, '{}'],
  ])
  try {
    const bundle = await bundleOf(scratch)
    const io = keep(scratch.root)
    const flags = policySendFlagsOf(['--to', server.address])
    assert.equal(await policySendCommand(flags, io, { env: noCi }), 0)
    assert.equal(server.seen.length, 1)
    const [first] = server.seen
    assert.ok(first)
    assert.equal(first.method, 'PUT')
    assert.equal(first.url, `/_baori/v1/policies/${scratch.policy}`)
    assert.equal(first.type, 'application/vnd.dev.sigstore.bundle.v0.3+json')
    assert.deepEqual(first.body, bundle)
    assert.match(io.lines.join('\n'), /stored trust policy sequence 1\./u)
    await policySendCommand(flags, io, { env: noCi })
    assert.match(io.lines.at(-1) ?? '', /already holds .* nothing changed/u)
    await assert.rejects(
      policySendCommand(flags, io, { env: { CI: 'true' } }),
      code('policy-send-ci', /not run in CI/u),
    )
    assert.equal(server.seen.length, 2)
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation AC-25
void test('AC-25: every common CI variable is refused, and an off value is not CI', () => {
  for (const name of ['CI', 'GITHUB_ACTIONS', 'GITLAB_CI', 'JENKINS_URL', 'BUILDKITE'])
    assert.ok(ciIsSet({ [name]: 'true' }), name)
  assert.ok(ciIsSet({ CI: '1' }))
  for (const off of ['', 'false', '0', ' FALSE ']) assert.ok(!ciIsSet({ CI: off }), `CI=${off}`)
  assert.ok(!ciIsSet({}))
})

// @obligation AC-25
void test('AC-25: the runtime refusal is printed with its own code, chain code and sentence', async () => {
  const scratch = scratchProject()
  const reply = {
    code: 'chain-refused',
    chain_code: 'policy-signer-outside',
    sentence: 'Sign the policy with a key\nof the current policy.',
    extra: 'secret-body',
  }
  const server = await runtime([
    [409, JSON.stringify(reply)],
    [403, 'not json'],
    [400, '{"code":"BAD CODE","sentence":""}'],
    [500, '[1]'],
  ])
  try {
    await bundleOf(scratch)
    const flags = policySendFlagsOf(['--to', server.address])
    const io = keep(scratch.root)
    await assert.rejects(policySendCommand(flags, io, { env: noCi }), (error: Error) => {
      assert.equal((error as { code?: string }).code, 'policy-send-refused')
      assert.match(error.message, /chain-refused \(policy-signer-outside\)/u)
      assert.match(error.message, /Sign the policy with a key of the current policy\./u)
      assert.ok(!error.message.includes('secret-body'))
      return true
    })
    await assert.rejects(
      policySendCommand(flags, io, { env: noCi }),
      code('policy-send-refused', /http-403/u),
    )
    await assert.rejects(
      policySendCommand(flags, io, { env: noCi }),
      code('policy-send-refused', /http-400.*gave no reason/u),
    )
    await assert.rejects(
      policySendCommand(flags, io, { env: noCi }),
      code('policy-send-refused', /http-500/u),
    )
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation AC-25
void test('AC-25: addresses are https, or loopback http, with no credentials, path or Eliyce and Egret host', () => {
  assert.equal(runtimeOrigin('https://agent.example.test/'), 'https://agent.example.test')
  assert.equal(runtimeOrigin('http://localhost:8080'), 'http://localhost:8080')
  assert.equal(runtimeOrigin('http://[::1]:9'), 'http://[::1]:9')
  assert.throws(() => runtimeOrigin('http://agent.example.test'), code('policy-send-insecure'))
  assert.throws(() => runtimeOrigin('ftp://127.0.0.1'), code('policy-send-insecure'))
  const insecure = (): string => runtimeOrigin('http://user:pw@agent.example.test')
  assert.throws(insecure, (error: Error) => {
    assert.ok(!error.message.includes('pw'))
    return true
  })
  assert.throws(() => runtimeOrigin('nonsense'), code('bad-flag', /not an address/u))
  assert.throws(
    () => runtimeOrigin('https://u:p@agent.example.test'),
    code('bad-flag', /user name/u),
  )
  assert.throws(() => runtimeOrigin('https://agent.example.test/x'), code('bad-flag', /no path/u))
  assert.throws(
    () => runtimeOrigin('https://agent.example.test/?a=1'),
    code('bad-flag', /no path/u),
  )
  assert.throws(() => runtimeOrigin('https://api.eliyce.com'), code('bad-flag', /Eliyce, Egret/u))
  assert.throws(
    () => runtimeOrigin('https://egret.example.test'),
    code('bad-flag', /Eliyce, Egret/u),
  )
})

// @obligation AC-25
void test('AC-25: look-alike Eliyce and Egret hosts, baori.ai, plain IPs and names under .localhost are refused', () => {
  for (const address of [
    'https://eliyce-cloud.com',
    'https://eliyceapp.io',
    'https://my-egret.example.test',
    'https://api.baori.ai',
    'https://baori.ai',
  ])
    assert.throws(() => runtimeOrigin(address), code('bad-flag', /Baori address/u), address)
  assert.throws(() => runtimeOrigin('https://203.0.113.7'), code('bad-flag', /host name/u))
  assert.throws(() => runtimeOrigin('https://[2001:db8::7]'), code('bad-flag', /host name/u))
  assert.throws(() => runtimeOrigin('http://anything.localhost'), code('policy-send-insecure'))
  assert.equal(runtimeOrigin('http://127.0.0.1:9'), 'http://127.0.0.1:9')
  assert.equal(
    runtimeOrigin('https://notbaori.ai.example.test'),
    'https://notbaori.ai.example.test',
  )
})

// @obligation AC-25
void test('AC-25: CodeBuild, Bitrise, AppVeyor and Semaphore count as CI without CI set', () => {
  for (const name of ['CODEBUILD_BUILD_ID', 'BITRISE_IO', 'APPVEYOR', 'SEMAPHORE'])
    assert.ok(ciIsSet({ [name]: 'build-1' }), name)
})

// @obligation AC-25
void test('AC-25: the flags are --to and nothing else', () => {
  assert.deepEqual(policySendFlagsOf(['--to', 'https://a.example.test']), {
    to: 'https://a.example.test',
  })
  assert.throws(() => policySendFlagsOf([]), code('bad-flag', /needs --to/u))
  assert.throws(() => policySendFlagsOf(['--to']), code('bad-flag'))
  assert.throws(() => policySendFlagsOf(['--to', 'x', '--key', 'k']), code('bad-flag'))
  assert.throws(() => policySendFlagsOf(['--to', 'x', 'extra']), code('bad-flag'))
})
