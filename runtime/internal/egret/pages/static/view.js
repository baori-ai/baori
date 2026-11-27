// The names page (I27). Egret frames this page in its own screen, or opens it in a window, and hands the link by
// postMessage. The Egret window is the parent when this page is framed and the window that opened it otherwise. A
// message is used only when it comes from the pinned Egret origin and from that one window, and every message back
// names that origin as its targetOrigin, never "*". Messages back carry codes alone, never a name: the names are drawn
// here, inside this page, where Egret's page code cannot read them. The link travels only in the Baori-View-Link
// header with a passkey answer bound to its nonce, never in the page address. This script opens no frame and writes
// every answer as text.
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

// show draws the names of the reach in this page and tells Egret it was shown, without a name.
const show = (body) => {
  answer.replaceChildren()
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
