// A small stand-in DOM that runs one page script of pages/static in a scenario and prints what it did as JSON. The Go
// tests of this package run it with node: node dom.mjs <script> <scenario>. A passkey scenario is JSON: the form's kind
// and, for each try, what the server and the browser do. The clock stands still until a scenario moves it.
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
  getAttribute(name) {
    return this.attributes[name] ?? null
  }
  removeAttribute(name) {
    delete this.attributes[name]
  }
  toggleAttribute(name, on) {
    if (on) this.setAttribute(name, '')
    else this.removeAttribute(name)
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

const state = { focused: null, posts: [], fetches: [], timers: new Map(), now: 0, forms: [] }

const clock = {
  set: (fn, wait) => {
    const id = state.timers.size + 1
    state.timers.set(id, { fn, at: state.now + wait, on: true })
    return id
  },
  clear: (id) => {
    const timer = state.timers.get(id)
    if (timer) timer.on = false
  },
  move: (ms) => {
    state.now += ms
    for (const timer of state.timers.values())
      if (timer.on && timer.at <= state.now) {
        timer.on = false
        timer.fn()
      }
  },
}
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
  querySelectorAll: (selector) => (selector === 'form[data-passkey]' ? state.forms : []),
  createElement: (tag) => new El(tag),
}

const names = ['Ada Lovelace', 'Grace Hopper']
const b64url = (text) => Buffer.from(text).toString('base64url')
const link = b64url(
  JSON.stringify({
    payload: Buffer.from(JSON.stringify({ nonce: 'n'.repeat(22) })).toString('base64'),
  }),
)

const CHALLENGE = { id: 'c1', challenge: b64url('challenge'), rp_id: 'runtime.example' }

const fetch = async (path, init) => {
  state.fetches.push({ path, headers: init.headers })
  if (path.endsWith('/challenge')) {
    return {
      ok: true,
      json: async () => CHALLENGE,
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

const run = (over = {}) => {
  const context = vm.createContext({
    document,
    window,
    navigator,
    fetch,
    AbortController,
    TextDecoder,
    atob,
    btoa,
    Uint8Array,
    JSON,
    Map,
    setTimeout: clock.set,
    clearTimeout: clock.clear,
    console,
    ...over,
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

const never = new Promise(() => {})

// servers are what the challenge route can do to a request: each gives what fetch gives, and none minds the signal.
const servers = {
  ok: async () => ({ ok: true, json: async () => CHALLENGE }),
  refused: async ({ code, sentence }) => ({ ok: false, json: async () => ({ code, sentence }) }),
  page: async () => ({
    ok: false,
    json: async () => {
      throw new SyntaxError('not JSON')
    },
  }),
  empty: async () => ({ ok: true, json: async () => ({}) }),
  down: async () => {
    throw new TypeError('Failed to fetch')
  },
  silent: () => never,
  cut: async () => ({ ok: true, json: () => never }),
  late: () => state.late.promise,
}

// passkeyForm is a form as the server renders it, with the fields its kind sends.
const passkeyForm = (kind) => {
  const button = new El('button', { name: 'button' })
  button.textContent = 'Add passkey'
  const status = new El('p', { name: 'status' })
  status.id = 'passkey-status'
  const field = new El('input', { name: 'field' })
  field.setAttribute('aria-describedby', 'code-hint')
  field.value = 'THE-CODE'
  const form = new El('form', {
    passkey: kind,
    purpose: 'go-live',
    binding: 'sha256:aa',
    challenge: '/_baori/v1/passkeys/challenge',
  })
  form.found = { 'button[type="submit"]': button, '[data-passkey-status]': status }
  const names = ['challenge_id', 'credential_id', 'client_data_json', 'attestation_object']
  const sent = [...names, 'authenticator_data', 'signature'].map((name) => [name, new El('input')])
  form.elements = Object.fromEntries(sent)
  if (kind === 'enrol') form.elements.code = field
  return { form, button, status, field }
}

// passkeyTries submits the form once for each try and reports how the page stood while it waited and after it.
const passkeyTries = async ({ kind, tries }) => {
  const { form, button, status, field } = passkeyForm(kind)
  state.forms = [form]
  const asks = []
  const calls = []
  let at = {}
  let sent = 0
  form.submit = () => {
    sent += 1
  }
  const passkey = (call) => async (options) => {
    calls.push({ call, options })
    if (at.browser) throw Object.assign(new Error('the browser said no'), { name: at.browser })
    const part = new Uint8Array([1]).buffer
    return {
      rawId: part,
      response: {
        clientDataJSON: part,
        attestationObject: part,
        authenticatorData: part,
        signature: part,
      },
    }
  }
  const settled = async () => {
    for (let i = 0; i < 10; i++) await settle()
  }
  const now = () => ({
    status: status.textContent,
    refused: status.getAttribute('data-refused') !== null,
    enabled: !button.disabled,
    label: button.textContent,
    invalid: field.getAttribute('aria-invalid') ?? '',
    describedBy: field.getAttribute('aria-describedby') ?? '',
    focused: state.focused?.dataset.name ?? '',
  })
  run({
    crypto: { getRandomValues: (into) => into },
    navigator: { credentials: { create: passkey('create'), get: passkey('get') } },
    fetch: (_, init) => {
      asks.push(JSON.parse(init.body))
      return servers[at.server](at)
    },
  })
  const stood = []
  for (at of tries) {
    state.late = Promise.withResolvers()
    state.focused = null
    form.listeners.submit({ preventDefault: () => {} })
    const waiting = now()
    await settled()
    clock.move(at.wait ?? 0)
    await settled()
    state.late.resolve(await servers.ok())
    await settled()
    stood.push({ waiting, after: now(), calls: calls.length, sent })
  }
  process.stdout.write(JSON.stringify({ asks, calls, tries: stood }))
}

const main = async () => {
  if (scenario.startsWith('{')) {
    await passkeyTries(JSON.parse(scenario))
    return
  }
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
