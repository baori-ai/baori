/** The made-up project the built CLI releases in test/unlock-egret-e2e.test.ts, and its stand-in Egret. */
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import https from 'node:https'
import { join } from 'node:path'

/** The project every end-to-end run pins. */
export const pinned = { id: 'P-01M8C40D2S6ANM5SDXQ5VNPSYS', name: 'unlock-egret' }

/** The files of the end-to-end project: one agent with one read tool, reached over http. */
export const projectFiles: Readonly<Record<string, string>> = {
  'package.json': '{"name":"unlock-egret","private":true,"type":"module"}\n',
  'package-lock.json': '{"lockfileVersion":3}\n',
  '.gitignore': '.baori/*\n!.baori/pinned/\n',
  '.baori/pinned/project.json': `${JSON.stringify(pinned)}\n`,
  'app/agents/refund/agent.yaml':
    'name: refund\nversion: 1.0.0\njob: Look up a made-up order for the end-to-end test.\nrisk: low\nentry: [http]\n' +
    'tools:\n  lookup: read\nbudget:\n  run: { money: { amount: 0.05, currency: EUR } }\n',
  'entries/agents.ts':
    "import { entry } from '../../../../dist/index.js'\nimport Refund from '../app/agents/refund/Refund.js'\n" +
    "entry.group({ prefix: 'shop', rateLimit: '60/min' }, () => {\n  entry(['http'], Refund)\n})\n",
  'app/tools/lookup.ts':
    "import { z } from 'zod'\nimport { Tool } from '../../../../../dist/index.js'\n" +
    "export class Lookup extends Tool {\n  override readonly key = 'lookup'\n" +
    '  override readonly input = z.strictObject({ order: z.string() })\n' +
    '  override readonly output = z.object({ status: z.string() })\n' +
    "  override run(): Promise<unknown> {\n    return Promise.resolve({ status: 'delivered' })\n  }\n}\n",
  'app/agents/refund/Refund.ts':
    "import { z } from 'zod'\nimport { Agent, type AgentFlow } from '../../../../../../dist/index.js'\n" +
    "import { Lookup } from '../../tools/lookup.js'\nexport default class Refund extends Agent {\n" +
    '  override readonly input = z.strictObject({ order: z.string().max(20) })\n' +
    '  override readonly output = z.object({ status: z.string() })\n' +
    '  override flow(): AgentFlow {\n    return this.step(Lookup).output((c) => ({ status: c.lookup.status }))\n  }\n}\n',
}

/** A throwaway certificate for 127.0.0.1, made with openssl, for the stand-in Egret. */
export function certificate(dir: string): { key: string; cert: string } {
  const key = join(dir, 'egret-key.pem')
  const cert = join(dir, 'egret-cert.pem')
  execFileSync(
    'openssl',
    [
      'req',
      '-x509',
      '-newkey',
      'ec',
      '-pkeyopt',
      'ec_paramgen_curve:prime256v1',
      '-pkeyopt',
      'ec_param_enc:named_curve',
      '-nodes',
      '-keyout',
      key,
      '-out',
      cert,
      '-days',
      '1',
      '-subj',
      '/CN=127.0.0.1',
      '-addext',
      'subjectAltName=IP:127.0.0.1',
    ],
    { stdio: 'ignore' },
  )
  return { key: readFileSync(key, 'utf8'), cert: readFileSync(cert, 'utf8') }
}

/** The stand-in Egret: it takes the enrol request and nothing else, so each sync is refused and waits. */
export function standInEgret(tls: { key: string; cert: string }): https.Server {
  return https.createServer(tls, (request, response) => {
    request.resume()
    request.on('end', () => {
      const enrol = request.method === 'POST' && request.url === '/connector/enrol'
      response.writeHead(enrol ? 200 : 503, { 'content-type': 'application/json' }).end('{}')
    })
  })
}

/** A relay that passes each call to the connector and keeps what the connector answered. */
