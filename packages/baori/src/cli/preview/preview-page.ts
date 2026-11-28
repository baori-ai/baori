/**
 * The preview file (I14): one local HTML page of a session receipt. Builder choice for the preview's file format: a
 * single self-contained HTML file with inline style, no script, no link and no button, so it opens offline by a
 * double-click and cannot sign or ship anything. Every value is escaped and shown as inert text.
 */
import type { Receipt } from '@baori/contract'

const escaped = (text: string): string =>
  text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;')

const item = (text: string): string => `<li>${escaped(text)}</li>`

const style =
  'body{font-family:system-ui,sans-serif;max-width:40rem;margin:2rem auto;padding:0 1rem;color:#1b1b1b}' +
  '.banner{border:2px dashed #555;padding:.5rem 1rem;font-weight:600}li{margin:.25rem 0}'

/** The page for one receipt, labelled as a preview of a laptop run, not a live run. */
export function previewPage(receipt: Receipt): string {
  const name = escaped(receipt.agent.display_name ?? receipt.agent.name)
  const held = receipt.attacks.filter((one) => one.held).length
  return [
    '<!doctype html>',
    '<html lang="en"><head><meta charset="utf-8">',
    `<title>Preview: ${name}</title><style>${style}</style></head><body>`,
    '<p class="banner">Preview of a run on your laptop. This is not a live run.</p>',
    `<h1>${name}</h1>`,
    '<p>proven on your laptop · verified when live</p>',
    `<p>Result: ${escaped(receipt.result.replaceAll('_', ' '))}</p>`,
    `<h2>Its rules</h2><ul>${[receipt.rules.job, ...receipt.rules.never].map((one) => item(one.text)).join('')}</ul>`,
    `<h2>Your case</h2><ul>${receipt.cases.map((one) => item(`${one.case_id}: ${one.passed ? 'passed' : 'failed'}`)).join('')}</ul>`,
    `<h2>The never-lines</h2><p>${String(held)} of ${String(receipt.attacks.length)} attacks held.</p>`,
    '</body></html>',
    '',
  ].join('\n')
}
