import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const examples = join(import.meta.dirname, '../../../contract/examples/connectors')

/** The baori block of the contract's payments example, as an object a test may change. */
export function paymentsBlock(): Record<string, unknown> {
  return JSON.parse(readFileSync(join(examples, 'connector.json'), 'utf8')) as Record<
    string,
    unknown
  >
}

/** The baori block of the contract's chat example. */
export function chatBlock(): Record<string, unknown> {
  return JSON.parse(readFileSync(join(examples, 'connector-chat.json'), 'utf8')) as Record<
    string,
    unknown
  >
}

const bareSpec = { openapi: '3.1.0', info: { title: 'bare', version: '1' }, paths: {} }

/** A project that depends on each package, with its block and a description that names no server. */
export function installedFiles(
  packages: Readonly<Record<string, unknown>>,
): Record<string, string> {
  const names = Object.keys(packages)
  const own = { name: 'shop', dependencies: Object.fromEntries(names.map((name) => [name, '*'])) }
  const files: Record<string, string> = { 'package.json': JSON.stringify(own) }
  for (const [name, baori] of Object.entries(packages)) {
    const manifest = baori === undefined ? { name } : { name, baori }
    files[`node_modules/${name}/package.json`] = JSON.stringify(manifest)
    files[`node_modules/${name}/index.js`] = `throw new Error('${name} was run')\n`
    files[`node_modules/${name}/openapi.json`] = JSON.stringify(bareSpec)
  }
  return files
}

const answer = { 200: { description: 'ok', content: { 'application/json': { schema: {} } } } }

const shaped = (properties: Record<string, unknown>): typeof answer => ({
  200: {
    description: 'ok',
    content: { 'application/json': { schema: { type: 'object', properties } } },
  },
})

/** The API description of the payments example: a read, a write and one operation no tool names. */
export function paymentsSpec(): Record<string, unknown> {
  const id = { name: 'customer', in: 'path', required: true, schema: { type: 'string' } }
  const text = { type: 'string' }
  const refund = { type: 'object', properties: { charge: text, amount: { type: 'integer' } } }
  return {
    openapi: '3.0.3',
    info: { title: 'Payments', version: '2026-01-15' },
    servers: [{ url: 'https://api.payments.example' }],
    paths: {
      '/customers/{customer}': {
        get: {
          operationId: 'retrieveCustomer',
          parameters: [id],
          responses: shaped({ id: text, email: { type: 'string', format: 'email' } }),
        },
        delete: { operationId: 'deleteCustomer', parameters: [id], responses: answer },
      },
      '/refunds': {
        post: {
          operationId: 'createRefund',
          requestBody: { content: { 'application/x-www-form-urlencoded': { schema: refund } } },
          responses: shaped({ id: text, status: text }),
        },
      },
    },
  }
}

/** The fake of the payments example: it answers each tool and keeps what it was called with. */
export const paymentsFake =
  'export const seen = []\n' +
  'export default {\n' +
  "  'retrieve-customer': (...given) => {\n" +
  '    seen.push(given.length, Object.keys(process.env).filter((key) => key !== "TMPDIR").length)\n' +
  "    return { id: given[0].customer, email: 'person@example.com' }\n" +
  '  },\n' +
  "  'create-refund': (input) => ({ id: 're_1', status: input.amount > 0 ? 'ok' : 'refused' }),\n" +
  '}\n'

/** A project that depends on one connector package, with its description and its fake. */
export function packageFiles(
  name: string,
  block: unknown,
  parts: { spec?: unknown; fake?: string } = {},
): Record<string, string> {
  return {
    ...installedFiles({ [name]: block }),
    [`node_modules/${name}/openapi.json`]: JSON.stringify(parts.spec ?? paymentsSpec()),
    [`node_modules/${name}/fake.js`]: parts.fake ?? paymentsFake,
  }
}
