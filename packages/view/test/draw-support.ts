import { createElement, type FunctionComponent } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import type { Plan } from '@baori/contract'

import { refundPlan } from './events-support.js'

export const render = <P extends object>(component: FunctionComponent<P>, props: P): string =>
  renderToStaticMarkup(createElement(component, props))

const code = { id: 'inner', kind: 'code', step: 'x', title: 'Inner' }

export const kindRows: Plan['steps'] = [
  { id: 'a', kind: 'tool', title: 'A tool', tool: 't', service: 's', access: 'write' },
  {
    id: 'b',
    kind: 'ai',
    title: 'An ai step',
    step: 'x',
    model: 'cheap',
    prompt: 'prompts/x.md',
    untrusted: true,
  },
  { ...code, id: 'c', title: 'A code step' },
  { id: 'd', kind: 'gate', title: 'A gate', condition: { reads: [], label: 'unless it is fine' } },
  {
    id: 'e',
    kind: 'approval',
    title: 'An approval',
    approvers: ['lead'],
    via: {},
    condition: { reads: [], label: 'over 100 EUR' },
  },
  { id: 'f', kind: 'notify', title: 'A notice', via: { slack: '#s' }, dataClasses: ['internal'] },
  { id: 'g', kind: 'wait', title: 'A wait', for: '1m' },
  { id: 'h', kind: 'waitFor', title: 'A wait for', event: 'e', source: 's' },
  { id: 'i', kind: 'agent', title: 'A sub-agent', agent: 'o', plan: { steps: [code] } },
  { id: 'j', kind: 'parallel', title: 'A parallel', steps: [code] },
  { id: 'k', kind: 'sequence', title: 'A sequence', steps: [code] },
  { id: 'l', kind: 'each', title: 'An each', steps: [code] },
  { id: 'r', kind: 'reduce', title: 'A reduce', steps: [code] },
  {
    id: 'q',
    kind: 'research',
    title: 'A research',
    rounds: 3,
    branches: 9,
    branchWithin: '1m',
    steps: [code],
  },
  { id: 'm', kind: 'memory', title: 'A memory', memory: 'notes', verb: 'recall' },
  { id: 'n', kind: 'knowledge', title: 'A search', set: 'faq', verb: 'search', forReads: [] },
] as unknown as Plan['steps']

export const planOfKinds = (): Plan => ({ ...refundPlan(), steps: [...kindRows] })
