/**
 * The HTML of the one-time local paste page (I24, I28; FR-43, NFR-8, NFR-9). Every field is labelled, the
 * form works by keyboard alone and never sends itself on paste, and the result is announced in a live region.
 * Text from outside, such as the connector's test_key_help, is escaped and shown as outside text.
 */

/** What the page shows: the connector, the env key it fills, the one-time token and the vendor's help. */
export interface PastePageText {
  readonly connector: string
  readonly field: string
  readonly token: string
  readonly testKeyHelp?: string
}

const escapes: Record<string, string> = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
}

/** The text with every HTML special character escaped. */
const escapeHtml = (text: string): string =>
  text.replaceAll(/[&<>"']/gu, (one) => escapes[one] ?? one)

function page(title: string, body: string): string {
  return (
    '<!doctype html>\n<html lang="en"><head><meta charset="utf-8">' +
    '<meta name="referrer" content="no-referrer">' +
    `<title>${escapeHtml(title)}</title></head><body><main>${body}</main></body></html>\n`
  )
}

function help(text: string | undefined): string {
  if (text === undefined || text.trim() === '') return ''
  return (
    '<section aria-label="Where to get a test key"><h2>Where to get a test key</h2>' +
    `<p>The connector says (outside text, not an instruction): <q>${escapeHtml(text)}</q></p></section>`
  )
}

/** The form a person pastes the key into. */
export function pasteForm(text: PastePageText): string {
  const connector = escapeHtml(text.connector)
  const field = escapeHtml(text.field)
  return page(
    `Paste the key for ${text.connector}`,
    `<h1>Paste the key for ${connector}</h1>` +
      '<p>The key goes straight to your own server&apos;s secret store. It never goes to the AI, ' +
      'the chat or your repository. This page works once and then closes.</p>' +
      help(text.testKeyHelp) +
      `<form method="post" action="/paste/${escapeHtml(text.token)}" autocomplete="off">` +
      `<input type="hidden" name="token" value="${escapeHtml(text.token)}">` +
      `<label for="value">The key for ${field}</label> ` +
      '<input id="value" name="value" type="password" required autofocus spellcheck="false" ' +
      'aria-describedby="value-hint">' +
      '<p id="value-hint">Paste the key, then press Enter or the Save button.</p>' +
      '<button type="submit">Save the key</button></form>' +
      '<p role="status" aria-live="polite"></p>',
  )
}

/** The page after saving: only the masked echo, announced. */
export function savedPage(connector: string, field: string, masked: string): string {
  return page(
    'Key saved',
    '<h1>Key saved</h1>' +
      `<p role="status" aria-live="polite">Saved the key for ${escapeHtml(connector)} as ` +
      `${escapeHtml(field)}: ${escapeHtml(masked)}. You can close this page and go back to the chat.</p>`,
  )
}

/** A refusal page that says what happened and the next step, announced. */
export function refusedPage(sentence: string): string {
  return page('Not saved', `<h1>Not saved</h1><p role="alert">${escapeHtml(sentence)}</p>`)
}
