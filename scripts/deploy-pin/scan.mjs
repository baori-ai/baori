// The no-private-key scan: no tracked file holds a PEM private key block or a private key header.
import { spawnSync } from 'node:child_process'
import { createPrivateKey } from 'node:crypto'
import { join } from 'node:path'
import { readText, refuse } from './sign.mjs'

// Built from parts, so this file holds no header itself.
const PRIVATE_HEADER = new RegExp(['-----BEGIN ', '(?:[A-Z0-9]+ )*', 'PRIVATE KEY-----'].join(''))
const BLOCK = /-----BEGIN [^-]+-----[\s\S]*?-----END [^-]+-----/g

/** Tracked files allowed to hold a private key header: the rule fixture that proves the security rule's own check.
 * Its block is checked to hold no key Node can read, so a real key there still fails the scan. */
const ALLOWED_PRIVATE_HEADERS = [
  '.paqad/scripts/rules/baori/security-by-default/001-no-provider-keys/__fixtures__/fail/auth.go',
]

const holdsKey = (text) =>
  (text.match(BLOCK) ?? []).some((block) => {
    try {
      createPrivateKey(block)
      return true
    } catch {
      return false
    }
  })

/** Every tracked file holding a private key header, but an allowed fixture whose block is no key. */
export const scanPrivateKeys = (root) => {
  const listed = spawnSync('git', ['ls-files', '-z'], {
    cwd: root,
    encoding: 'utf8',
    maxBuffer: 1 << 28,
  })
  if (listed.status !== 0)
    refuse(`${root} is not a git checkout, so its tracked files cannot be scanned.`)
  return listed.stdout
    .split('\0')
    .filter(Boolean)
    .filter((file) => {
      const text = readText(join(root, file))
      if (!PRIVATE_HEADER.test(text)) return false
      return !ALLOWED_PRIVATE_HEADERS.includes(file) || holdsKey(text)
    })
}
