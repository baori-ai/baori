// Asks the browser for the server passkey on a passkey form, fills its hidden fields and sends it. A form marked
// data-passkey="assert" answers a challenge for its data-purpose and data-binding; data-passkey="enrol" registers a
// new ES256 passkey that can be found again. The server checks an enrol code before it gives a challenge, so a refused
// code never gets as far as the browser making a passkey. Each failure has words of its own, and the button comes back.
const b64 = (buffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
const bytes = (text) =>
  Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

const heading = document.querySelector('h1')
if (heading && !document.querySelector('[role="alert"]')) {
  heading.tabIndex = -1
  heading.focus()
}
const alert = document.querySelector('[role="alert"]')
if (alert) {
  alert.tabIndex = -1
  alert.focus()
}

const words = {
  server: 'The server did not answer. Nothing changed. Try again.',
  browser:
    'This browser could not use a passkey here. Nothing changed. Try another browser or device.',
  cancelled: 'Passkey cancelled. Nothing changed. Try again when you are ready.',
  // A device that cannot keep a discoverable passkey ends in the same error as a cancel, so these words name both.
  notAdded:
    'No passkey was added. It was cancelled, or this browser or device cannot keep one. Nothing changed. Try again, or use another browser or device.',
  none: 'No passkey for this server on this device? Ask the server owner for an enrol code to add one.',
}

// serverWait is how long the page waits for a challenge, the request and its body together.
const serverWait = 10000

// Told is a failure with the words the page shows for it, and the server's refusal code when it gave one.
class Told extends Error {
  constructor(sentence, code) {
    super(sentence)
    this.code = code
  }
}

const filled = (value) => typeof value === 'string' && value !== ''

// readChallenge asks the server for a challenge and reads it whole.
const readChallenge = async (path, ask, signal) => {
  const asked = await fetch(path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(ask),
    signal,
  })
  const body = await asked.json()
  if (!asked.ok) throw new Told(filled(body.sentence) ? body.sentence : words.server, body.code)
  if (![body.id, body.challenge, body.rp_id].every(filled)) throw new Told(words.server)
  return { id: body.id, rpId: body.rp_id, challenge: bytes(body.challenge) }
}

// challengeFor is the server's part: until it gives a challenge, every failure is the server's. The timer ends the wait
// even when the request ignores its abort signal, and an answer that comes later is not read.
const challengeFor = async (path, ask) => {
  const abort = new AbortController()
  let timer
  const late = new Promise((_, reject) => {
    timer = setTimeout(() => {
      reject(new Told(words.server))
      abort.abort()
    }, serverWait)
  })
  try {
    return await Promise.race([readChallenge(path, ask, abort.signal), late])
  } catch (error) {
    throw error instanceof Told ? error : new Told(words.server)
  } finally {
    clearTimeout(timer)
  }
}

// create makes the new passkey. The confirm forms name no passkey, so the browser must be able to find this one by the
// server alone: it asks for a discoverable one.
const create = async ({ challenge, rpId }) => {
  const made = await navigator.credentials.create({
    publicKey: {
      challenge,
      rp: { id: rpId, name: 'Baori' },
      user: {
        id: crypto.getRandomValues(new Uint8Array(16)),
        name: 'Baori server passkey',
        displayName: 'Baori',
      },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
      attestation: 'none',
      authenticatorSelection: {
        residentKey: 'required',
        requireResidentKey: true,
        userVerification: 'required',
      },
    },
  })
  return {
    credential_id: b64(made.rawId),
    client_data_json: b64(made.response.clientDataJSON),
    attestation_object: b64(made.response.attestationObject),
  }
}

const assert = async ({ challenge, rpId }) => {
  const got = await navigator.credentials.get({
    publicKey: { challenge, rpId, userVerification: 'required' },
  })
  return {
    credential_id: b64(got.rawId),
    client_data_json: b64(got.response.clientDataJSON),
    authenticator_data: b64(got.response.authenticatorData),
    signature: b64(got.response.signature),
  }
}

const isCancel = (error) => error.name === 'NotAllowedError' || error.name === 'AbortError'

for (const form of document.querySelectorAll('form[data-passkey]')) {
  const enrol = form.dataset.passkey === 'enrol'
  const button = form.querySelector('button[type="submit"]')
  const status = form.querySelector('[data-passkey-status]')
  const field = enrol ? form.elements.code : null
  const hint = field?.getAttribute('aria-describedby')
  const label = button.textContent

  // tell shows words as text. A failure other than a cancel is drawn as a refusal.
  const tell = (sentence, refused) => {
    status.textContent = sentence
    status.toggleAttribute('data-refused', refused)
  }
  // mark ties the field to the sentence when the code in it is at fault, and takes that back on the next try.
  const mark = (faulty) => {
    if (!field) return
    if (faulty) field.setAttribute('aria-invalid', 'true')
    else field.removeAttribute('aria-invalid')
    field.setAttribute('aria-describedby', faulty ? hint + ' ' + status.id : hint)
  }
  const failed = (error) => {
    button.disabled = false
    button.textContent = label
    const cancelled = !(error instanceof Told) && isCancel(error)
    if (cancelled) tell(enrol ? words.notAdded : words.cancelled + ' ' + words.none, false)
    else tell(error instanceof Told ? error.message : words.browser, true)
    const faulty = enrol && error.code === 'passkey-enrol-code'
    mark(faulty)
    const next = faulty ? field : button
    next.focus()
  }

  form.addEventListener('submit', async (event) => {
    event.preventDefault()
    button.disabled = true
    button.textContent = 'Confirming'
    mark(false)
    tell('Waiting for your passkey.', false)
    try {
      const challenge = await challengeFor(
        form.dataset.challenge,
        enrol
          ? { purpose: 'enrol', binding: '', code: field.value }
          : { purpose: form.dataset.purpose, binding: form.dataset.binding },
      )
      const answer = await (enrol ? create(challenge) : assert(challenge))
      for (const [name, value] of Object.entries({ challenge_id: challenge.id, ...answer }))
        form.elements[name].value = value
      form.submit()
    } catch (error) {
      failed(error)
    }
  })
}
