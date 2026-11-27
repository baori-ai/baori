// Asks the browser for the server passkey on a passkey form, fills its hidden fields and sends it. A form marked
// data-passkey="assert" answers a challenge for its data-purpose and data-binding; data-passkey="enrol" registers a
// new ES256 passkey. Nothing is sent when the person cancels: the button comes back.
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

for (const form of document.querySelectorAll('form[data-passkey]')) {
  const button = form.querySelector('button[type="submit"]')
  const status = form.querySelector('[data-passkey-status]')
  const label = button.textContent
  const set = (name, value) => {
    form.elements[name].value = value
  }
  form.addEventListener('submit', async (event) => {
    event.preventDefault()
    button.disabled = true
    button.textContent = 'Confirming'
    status.textContent = 'Waiting for your passkey.'
    try {
      const enrol = form.dataset.passkey === 'enrol'
      const asked = await fetch(form.dataset.challenge, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          purpose: enrol ? 'enrol' : form.dataset.purpose,
          binding: enrol ? '' : form.dataset.binding,
        }),
      })
      if (!asked.ok) throw new Error('challenge')
      const challenge = await asked.json()
      set('challenge_id', challenge.id)
      if (enrol) {
        const made = await navigator.credentials.create({
          publicKey: {
            challenge: bytes(challenge.challenge),
            rp: { id: challenge.rp_id, name: 'Baori' },
            user: {
              id: crypto.getRandomValues(new Uint8Array(16)),
              name: 'Baori server passkey',
              displayName: 'Baori',
            },
            pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
            attestation: 'none',
            authenticatorSelection: { userVerification: 'required' },
          },
        })
        set('credential_id', b64(made.rawId))
        set('client_data_json', b64(made.response.clientDataJSON))
        set('attestation_object', b64(made.response.attestationObject))
      } else {
        const got = await navigator.credentials.get({
          publicKey: {
            challenge: bytes(challenge.challenge),
            rpId: challenge.rp_id,
            userVerification: 'required',
          },
        })
        set('credential_id', b64(got.rawId))
        set('client_data_json', b64(got.response.clientDataJSON))
        set('authenticator_data', b64(got.response.authenticatorData))
        set('signature', b64(got.response.signature))
      }
      form.submit()
    } catch {
      button.disabled = false
      button.textContent = label
      status.textContent = 'Passkey cancelled. Nothing changed. Try again when you are ready.'
    }
  })
}
