import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { goDeploy } from '../src/cli/deploy/deploy-command.js'
import {
  bundleOf,
  customerSecret,
  deployArgs,
  digest,
  fresh,
  goAnswers,
  inShop,
  keepSigned,
  printed,
  runIn,
  seamsOf,
  type Shop,
} from './ship/ship-deploy-support.js'

// @obligation AC-57
void test('AC-57: release, ship and deploy are *-command.ts files registered once in main.ts', () => {
  const source = readFileSync(join(import.meta.dirname, '../src/cli/main.ts'), 'utf8')
  assert.equal(source.split("['ship',").length - 1, 1)
  assert.equal(source.split("['deploy',").length - 1, 1)
  const files: [string, string][] = [
    ['release', 'release-command.ts'],
    ['release', 'release-flags.ts'],
    ['ship', 'ship-command.ts'],
    ['ship', 'ship-flags.ts'],
    ['deploy', 'deploy-command.ts'],
    ['deploy', 'deploy-flags.ts'],
  ]
  for (const [folder, file] of files) {
    assert.ok(existsSync(join(import.meta.dirname, '../src/cli', folder, file)), file)
  }
})

// @obligation AC-56
void test('AC-56: a failed deploy step is named with how to recover, and a rerun of deploy is safe', () =>
  inShop(async (shop) => {
    const sent = fresh()
    keepSigned(shop)
    const noEngine = goAnswers(
      sent,
      '{"ok":false,"step":"reach the target","code":"deploy-no-engine","message":"no engine","recover":"Start docker."}',
      2,
    )
    const refused = await runIn(shop, deployArgs(shop), seamsOf(sent, { runDeploy: noEngine }))
    assert.equal(refused.code, 1)
    assert.match(
      printed(refused.io),
      /stopped at the step "reach the target" \(deploy-no-engine\): no engine\. Start docker\./,
    )
    for (const run of [1, 2]) {
      const done = await runIn(shop, deployArgs(shop), seamsOf(sent))
      assert.ok(run > 0)
      assert.equal(done.code, 0, printed(done.io))
      assert.ok(done.io.lines.includes(`deployed ${digest} on server for production`))
    }
  }))

async function refuses(shop: Shop, args: readonly string[], want: RegExp): Promise<number> {
  const sent = fresh()
  const { io, code } = await runIn(shop, args, seamsOf(sent))
  assert.equal(code, 1)
  assert.match(printed(io), want)
  return sent.deploys.length
}

// @obligation AC-55
void test('AC-55: deploy --target server refuses an unset key, a tag-only, unsigned or wrong-key image before any change', () =>
  inShop(async (shop) => {
    keepSigned(shop)
    const args = deployArgs(shop)
    const keyAt = args.indexOf('--key')
    const noKey = args.filter((_arg, at) => at !== keyAt && at !== keyAt + 1)
    const tagOnly = args.map((arg) => (arg.includes('@sha256') ? 'registry.test/shop:latest' : arg))
    const unsigned = args.map((arg) =>
      arg.endsWith('signature.bundle') ? join(shop.root, 'none') : arg,
    )
    const cases: [readonly string[], RegExp][] = [
      [noKey, /no --key was given\. There is no default key/],
      [tagOnly, /not named by digest/],
      [unsigned, /no signed payload and signature/],
      [deployArgs(shop, join(shop.root, 'wrong.pub')), /not signed with the key given by --key/],
      [['deploy', '--image', 'x'], /needs a target/],
    ]
    for (const [given, want] of cases) assert.equal(await refuses(shop, given, want), 0)
    writeFileSync(
      join(shop.root, '.baori/ship/signature.bundle'),
      bundleOf('another payload', true),
    )
    assert.equal(await refuses(shop, args, /not signed with the key given by --key/), 0)
  }))

// @obligation AC-55
void test('AC-55: the Go deploy command has no default key in any environment', async () => {
  const ran = await goDeploy(['--target', 'server', '--image', `registry.test/shop@${digest}`])
  const result = JSON.parse(ran.stdout.trim()) as { ok: boolean; code: string }
  assert.equal(result.ok, false)
  assert.equal(result.code, 'deploy-key-unset')
})

// @obligation AC-59
void test('AC-59: no secret value reaches the output, an error or anything sent to the Go command', () =>
  inShop(async (shop) => {
    const sent = fresh()
    keepSigned(shop)
    const echoing = goAnswers(
      sent,
      `{"ok":false,"step":"deploy","code":"deploy-failed","message":"saw ${customerSecret}","recover":"Again."}`,
      2,
    )
    const echoed = await runIn(shop, deployArgs(shop), seamsOf(sent, { runDeploy: echoing }))
    assert.equal(echoed.code, 1)
    assert.ok(!printed(echoed.io).includes(customerSecret), printed(echoed.io))
    assert.ok(!sent.deploys.flat().join(' ').includes(customerSecret))
    const silent = seamsOf(sent, {
      runDeploy: () => Promise.resolve({ stdout: '', stderr: `go: ${customerSecret}`, code: 1 }),
    })
    const quiet = await runIn(shop, deployArgs(shop), silent)
    assert.match(printed(quiet.io), /run the deploy command/)
    assert.ok(!printed(quiet.io).includes(customerSecret))
  }))

// @obligation AC-54
void test('AC-54: deploy --estimate prints the word estimate beside every number', () =>
  inShop(async (shop) => {
    const sent = fresh()
    const estimate = {
      ok: true,
      step: 'estimate',
      estimate: {
        line: 'estimate: 0.00 USD a month (estimate)',
        basis: ['1 lanes, 0 reserved, 1024 MB each'],
      },
    }
    const seams = seamsOf(sent, { runDeploy: goAnswers(sent, JSON.stringify(estimate)) })
    const { io, code } = await runIn(
      shop,
      ['deploy', '--target', 'server', '--key', shop.trusted, '--estimate'],
      seams,
    )
    assert.equal(code, 0)
    const numbered = io.lines.filter((text) => /\d/.test(text))
    assert.equal(numbered.length, 2)
    for (const line of numbered) assert.match(line, /estimate/)
    assert.equal(sent.deploys[0]?.includes('--estimate'), true)
  }))
