// The viewing link page (I27). Egret opens this page in its own window and hands the link by postMessage. A message
// is used only when it comes from the pinned Egret origin and from the window that opened this page, and every
// message back names that origin as its targetOrigin, never "*". The link travels only in the Baori-View-Link header
// with a passkey answer bound to its nonce, never in the page address. This script opens no frame and writes every
// answer as text.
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

// tell answers Egret, only at the pinned origin.
const tell = (message) => {
  if (window.opener) window.opener.postMessage(message, origin)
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

// show writes an answered view: the names of the reach, or the changes the AI made.
const show = (body) => {
  answer.replaceChildren()
  if (body.purpose === 'names') {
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
  } else {
    add(
      answer,
      'p',
      `Releases by the AI since the last person-signed release: ${body.releases_by_ai ?? 0}.`,
    )
    const files = add(answer, 'ul', '')
    for (const file of body.files ?? [])
      add(files, 'li', `${file.path}: ${file.added} added, ${file.removed} removed`)
    const lines = (body.lines ?? []).map((line) => `${line.op} ${line.file}: ${line.text}`)
    add(answer, 'pre', lines.join('\n'))
    if (body.cut) {
      add(
        answer,
        'p',
        `Showing ${lines.length} of ${body.total_lines} changed lines. The full diff is on the laptop.`,
      )
    }
  }
  answer.hidden = false
  status.textContent = 'Shown. Close this window when you are done.'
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

if (!window.opener) {
  refuse('opened-without-egret')
} else {
  window.addEventListener('message', (event) => {
    if (event.origin !== origin || event.source !== window.opener || link !== null) return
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
