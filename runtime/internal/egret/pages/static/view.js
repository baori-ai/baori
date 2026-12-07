// The view-link pages: the names page (I27), and the comparison and the samples pages (13.7), told apart by the page's
// data-kind. Egret frames the page in its own screen, or opens it in a window, and hands the link by postMessage. The
// Egret window is the parent when this page is framed and the window that opened it otherwise. A message is used only
// when it comes from the pinned Egret origin and from that one window, and every message back names that origin as its
// targetOrigin, never "*". Messages back carry codes alone, never a name, a setting or a sample: the answer is drawn
// here, inside this page, where Egret's page code cannot read it. The link travels only in the Baori-View-Link header
// with a passkey answer bound to its nonce, never in the page address. This script opens no frame, adds no confirm
// button (the confirmation window is the Go live page) and writes every answer as text.
const view = document.querySelector('[data-view]')
const origin = view.dataset.egretOrigin
const status = view.querySelector('[data-view-status]')
const ask = view.querySelector('[data-view-ask]')
const button = ask.querySelector('button')
const answer = view.querySelector('[data-view-answer]')
const sentences = new Map(
  [...view.querySelectorAll('[data-view-sentences] li')].map((item) => [
    item.dataset.code,
    item.textContent,
  ]),
)
const sentence = (code) => sentences.get(code) ?? sentences.get('failed')

const b64 = (buffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
const bytes = (text) =>
  Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))
const text = (raw) => new TextDecoder().decode(raw)

// peer is the Egret window: the parent when this page is framed, else the window that opened it, else none.
const peer = window.parent !== window ? window.parent : window.opener

// tell answers Egret with a code alone, only at the pinned origin.
const tell = (message) => {
  if (peer) peer.postMessage(message, origin)
}

const heading = document.querySelector('h1')
heading.tabIndex = -1
heading.focus()

// refuse shows the plain sentence of a code as an alert and tells Egret the code alone.
const refuse = (code) => {
  status.setAttribute('role', 'alert')
  status.textContent = sentence(code)
  status.tabIndex = -1
  status.focus()
  tell({ type: 'baori-view-done', result: code })
}

let link = null

// nonceOf reads the nonce the passkey challenge is bound to from the link: base64url of a DSSE envelope.
const nonceOf = (value) => {
  const envelope = JSON.parse(text(bytes(value)))
  return JSON.parse(text(Uint8Array.from(atob(envelope.payload), (c) => c.charCodeAt(0)))).nonce
}

const add = (parent, tag, value) => {
  const element = document.createElement(tag)
  element.textContent = value
  parent.append(element)
  return element
}

// showNames draws the names of the reach.
const showNames = (body) => {
  const names = body.names ?? []
  add(
    answer,
    'p',
    names.length === 0
      ? 'This environment reaches no named person.'
      : 'People this environment reaches:',
  )
  const list = add(answer, 'ul', '')
  for (const name of names) add(list, 'li', name)
}

const word = (words, key) => words[key] ?? ''

// cell adds a table cell that names its column for the narrow layout, and gives the roles back that a block layout
// takes from the table in some browsers.
const cell = (row, tag, role, column, value) => {
  const element = add(row, tag, value)
  element.setAttribute('role', role)
  if (column) element.dataset.column = column
  return element
}

// itemCell draws the plain label first and the exact name in smaller text below it.
const itemCell = (row, item, column) => {
  const element = cell(row, 'td', 'cell', column, '')
  const label = document.createElement('span')
  label.textContent = item.label
  const name = document.createElement('span')
  name.className = 'name'
  name.textContent = item.agent === '' ? item.name : item.agent + ' · ' + item.name
  element.append(label, name)
  if (item.waiting) add(element, 'span', sentence('compare-waiting')).className = 'name'
  return element
}

// table draws one group of rows as a real table with column headers.
const table = (rows, title, words, columns) => {
  const section = add(answer, 'section', '')
  section.className = 'compare'
  const grid = document.createElement('table')
  grid.setAttribute('role', 'table')
  add(grid, 'caption', title)
  const head = add(grid, 'thead', '')
  const headRow = add(head, 'tr', '')
  headRow.setAttribute('role', 'row')
  const names = [word(words, 'item'), word(words, 'change'), columns[0].title, columns[1].title]
  for (const name of names) cell(headRow, 'th', 'columnheader', '', name).scope = 'col'
  const bodyElement = add(grid, 'tbody', '')
  for (const item of rows) {
    const row = add(bodyElement, 'tr', '')
    row.setAttribute('role', 'row')
    row.className = 'change-' + item.change
    itemCell(row, item, names[0])
    cell(row, 'td', 'cell', names[1], item.change_word).className = 'word'
    cell(row, 'td', 'cell', names[2], item.base)
    cell(row, 'td', 'cell', names[3], item.next)
  }
  section.append(grid)
}

// showCompare draws the comparison: the two columns, then the flows and the settings that differ, each row said in
// words. An empty state is one fixed sentence.
const showCompare = (body) => {
  const words = body.words ?? {}
  if (body.state !== 'differs') {
    add(answer, 'p', sentence('compare-' + body.state))
    return
  }
  if (body.flows.length > 0) table(body.flows, word(words, 'flows'), words, body.columns)
  if (body.settings.length > 0) table(body.settings, word(words, 'settings'), words, body.columns)
}

// showSamples draws the kept shadow samples, or the fixed sentence for none.
const showSamples = (body) => {
  const words = body.words ?? {}
  if (body.state !== 'ready' || (body.samples ?? []).length === 0) {
    add(answer, 'p', sentence('samples-none'))
    return
  }
  const list = add(answer, 'div', '')
  list.className = 'samples'
  for (const sample of body.samples) {
    const item = add(list, 'article', '')
    add(item, 'h2', sample.agent + ' · ' + sample.run)
    add(item, 'p', sample.at)
    for (const part of ['input', 'before', 'after']) {
      if (!sample[part]) continue
      add(item, 'p', word(words, part))
      add(item, 'pre', sample[part])
    }
    if (sample.cut) add(item, 'p', word(words, 'cut'))
  }
}

// show draws the answer in this page and tells Egret it was shown, without a name, a setting or a sample.
const show = (body) => {
  answer.replaceChildren()
  if (view.dataset.kind === 'samples') showSamples(body)
  else if (view.dataset.kind === 'compare') showCompare(body)
  else showNames(body)
  answer.hidden = false
  status.textContent = 'Shown. Close this when you are done.'
  tell({ type: 'baori-view-done', result: 'shown' })
}

button.addEventListener('click', async () => {
  button.disabled = true
  status.textContent = 'Waiting for your passkey.'
  let nonce
  try {
    nonce = nonceOf(link)
  } catch {
    ask.hidden = true
    refuse('view-link-bad')
    return
  }
  let assertion
  try {
    const asked = await fetch(view.dataset.challenge, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ purpose: 'view', binding: nonce }),
    })
    if (!asked.ok) throw new Error('challenge')
    const challenge = await asked.json()
    const got = await navigator.credentials.get({
      publicKey: {
        challenge: bytes(challenge.challenge),
        rpId: challenge.rp_id,
        userVerification: 'required',
      },
    })
    assertion = {
      challenge_id: challenge.id,
      credential_id: b64(got.rawId),
      client_data_json: b64(got.response.clientDataJSON),
      authenticator_data: b64(got.response.authenticatorData),
      signature: b64(got.response.signature),
    }
  } catch {
    button.disabled = false
    refuse('passkey-cancelled')
    return
  }
  ask.hidden = true
  try {
    const sent = await fetch(view.dataset.viewPath, {
      method: 'POST',
      headers: { 'content-type': 'application/json', [view.dataset.header]: link },
      body: JSON.stringify(assertion),
    })
    const body = await sent.json()
    if (!sent.ok) {
      refuse(body.code)
      return
    }
    show(body)
  } catch {
    refuse('failed')
  }
})

if (!peer) {
  refuse('opened-without-egret')
} else {
  window.addEventListener('message', (event) => {
    if (event.origin !== origin || event.source !== peer || link !== null) return
    if (!event.data || event.data.type !== 'baori-view-link' || typeof event.data.link !== 'string')
      return
    link = event.data.link
    status.textContent = 'Link received. Choose Show and confirm with your passkey.'
    ask.hidden = false
    button.focus()
    tell({ type: 'baori-view-received' })
  })
  tell({ type: 'baori-view-ready' })
  setTimeout(() => {
    if (link === null) refuse('opened-without-egret')
  }, 15000)
}
