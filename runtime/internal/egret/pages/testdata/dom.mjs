// A small stand-in DOM that runs one page script of pages/static in a scenario and prints what it did as JSON. The Go
// tests of this package run it with node: node dom.mjs <script> <scenario>.
import { readFileSync } from 'node:fs'
import vm from 'node:vm'

const [scriptPath, scenario] = process.argv.slice(2)
const egret = 'https://egret.example'

class El {
  constructor(tag, data = {}) {
    this.tag = tag
    this.dataset = { ...data }
    this.attributes = {}
    this.children = []
    this.textContent = ''
    this.hidden = false
    this.disabled = false
    this.tabIndex = 0
    this.listeners = {}
  }
  setAttribute(name, value) {
    this.attributes[name] = value
  }
  focus() {
    state.focused = this
  }
  append(child) {
    this.children.push(child)
  }
  replaceChildren() {
    this.children = []
  }
  addEventListener(type, fn) {
    this.listeners[type] = fn
  }
  querySelector(selector) {
    return this.found?.[selector] ?? null
  }
  querySelectorAll(selector) {
    return this.foundAll?.[selector] ?? []
  }
  text() {
    return [this.textContent, ...this.children.map((c) => c.text())].join(' ')
  }
}

const state = { focused: null, posts: [], fetches: [], timers: [] }
const elements = {}
const listeners = {}
const window = {
  closed: false,
  addEventListener: (type, fn) => {
    listeners[type] = fn
  },
  close() {
    if (window.opener) window.closed = true
  },
}
window.parent = window
window.opener = null
const peer = (name) => ({
  name,
  postMessage: (message, target) => state.posts.push({ to: name, message, target }),
})

const document = {
  querySelector: (selector) => elements[selector] ?? null,
  querySelectorAll: () => [],
  createElement: (tag) => new El(tag),
}

const names = ['Ada Lovelace', 'Grace Hopper']
const b64url = (text) => Buffer.from(text).toString('base64url')
const link = b64url(
  JSON.stringify({
    payload: Buffer.from(JSON.stringify({ nonce: 'n'.repeat(22) })).toString('base64'),
  }),
)

const fetch = async (path, init) => {
  state.fetches.push({ path, headers: init.headers })
  if (path.endsWith('/challenge')) {
    return {
      ok: true,
      json: async () => ({ id: 'c1', challenge: b64url('challenge'), rp_id: 'runtime.example' }),
    }
  }
  return {
    ok: true,
    json: async () => ({ purpose: 'names', environment: 'production', names }),
    headers: {},
  }
}
const navigator = {
  credentials: {
    get: async () => ({
      rawId: new Uint8Array([1]).buffer,
      response: {
        clientDataJSON: new Uint8Array([2]).buffer,
        authenticatorData: new Uint8Array([3]).buffer,
        signature: new Uint8Array([4]).buffer,
      },
    }),
  },
}

const heading = new El('h1')
elements.h1 = heading

const run = () => {
  const context = vm.createContext({
    document,
    window,
    navigator,
    fetch,
    TextDecoder,
    atob,
    btoa,
    Uint8Array,
    JSON,
    Map,
    setTimeout: (fn) => state.timers.push(fn),
    console,
  })
  vm.runInContext(readFileSync(scriptPath, 'utf8'), context)
}

const settle = () => new Promise((resolve) => setImmediate(resolve))

const report = (extra = {}) => {
  process.stdout.write(
    JSON.stringify({
      closed: window.closed,
      focused: state.focused?.dataset?.name ?? state.focused?.tag ?? null,
      posts: state.posts,
      fetches: state.fetches,
      ...extra,
    }),
  )
}

const viewPage = () => {
  const status = new El('p', { name: 'status' })
  const button = new El('button', { name: 'button' })
  const ask = new El('p', { name: 'ask' })
  ask.found = { button }
  ask.hidden = true
  const answer = new El('div', { name: 'answer' })
  answer.hidden = true
  const view = new El('section', {
    egretOrigin: egret,
    challenge: '/_baori/v1/passkeys/challenge',
    viewPath: '/_baori/v1/view',
    header: 'Baori-View-Link',
  })
  view.found = {
    '[data-view-status]': status,
    '[data-view-ask]': ask,
    '[data-view-answer]': answer,
  }
  const sentence = new El('li', { code: 'opened-without-egret' })
  sentence.textContent = 'Open this from Egret.'
  view.foundAll = { '[data-view-sentences] li': [sentence] }
  elements['[data-view]'] = view
  return { status, button, answer }
}

const main = async () => {
  if (scenario === 'done-opened' || scenario === 'done-alone') {
    const done = new El('p', { name: 'done' })
    done.setAttribute('role', 'status')
    elements['[data-done]'] = done
    if (scenario === 'done-opened') window.opener = peer('opener')
    run()
    report({ role: done.attributes.role })
    return
  }
  const page = viewPage()
  const egretWindow = peer('egret')
  if (scenario === 'view-framed') window.parent = egretWindow
  if (scenario === 'view-opened') window.opener = egretWindow
  run()
  const message = listeners.message
  if (message) {
    const data = { type: 'baori-view-link', link }
    message({ origin: 'https://evil.example', source: egretWindow, data })
    message({ origin: egret, source: peer('other'), data })
    message({ origin: egret, source: egretWindow, data })
    page.button.listeners.click()
    for (let i = 0; i < 10; i++) await settle()
  }
  report({
    status: page.status.textContent,
    answer: page.answer.text(),
    answerHidden: page.answer.hidden,
  })
}

await main()
