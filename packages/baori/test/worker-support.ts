import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'

import { compileAgent } from '../src/index.js'
import { startWorker, type RunningWorker } from '../src/worker/index.js'

/** The fixture project's folder. */
export const shopRoot = fileURLToPath(new URL('./__fixtures__/worker-shop/', import.meta.url))

let compiled: Promise<Plan> | undefined

/** The fixture's plan, compiled once. */
export const shopPlan = (): Promise<Plan> =>
  (compiled ??= compileAgent({ root: shopRoot, agent: 'shop' }))

/** A worker on the fixture project, on a free port. */
export async function startShop(): Promise<RunningWorker> {
  return startWorker({ root: shopRoot, plan: await shopPlan(), port: 0 })
}

/** One raw answer of the worker. */
export interface Raw {
  readonly status: number
  readonly text: string
  readonly json: Record<string, unknown>
}

function parsed(text: string): Record<string, unknown> {
  return text === '' ? {} : (JSON.parse(text) as Record<string, unknown>)
}

/** Posts one call the way the guard does. */
export async function post(worker: RunningWorker, route: string, body: object): Promise<Raw> {
  const response = await fetch(worker.url + route, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'shop', ...body }),
  })
  const text = await response.text()
  return { status: response.status, text, json: parsed(text) }
}

/** A context as the guard would hold it at the end of the flow. */
export const context = {
  input: { orderId: 'A-1', total: 140, subject: 'Refund', lines: [{ amount: 5 }] },
  ask: { amount: 120, orderId: 'A-1' },
}

/** The stated failure of an answer, read strictly. */
export function stated(raw: Raw): { message: string; retryable: boolean } {
  return raw.json.error as { message: string; retryable: boolean }
}
