import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import type { Acting } from './support.js'

export const PIN = '493817'

/** Why the proof with SoftHSM cannot run here. The job of the presence helpers sets the variable, so there it must. */
export const skip: string | false =
  process.env.BAORI_PRESENCE_REQUIRED === '1' ||
  (process.platform === 'linux' && spawnSync('softhsm2-util', ['--version']).status === 0)
    ? false
    : 'needs Linux with SoftHSM; the presence-helpers job runs it'

const libraries = ['/usr/lib/softhsm/libsofthsm2.so', '/usr/lib64/pkcs11/libsofthsm2.so']

/** A SoftHSM token in its own folder, with a P-256 key in the signature slot or with none. */
function token(folder: string, withKey: boolean): string {
  mkdirSync(join(folder, 'tokens'), { recursive: true })
  const conf = join(folder, 'softhsm2.conf')
  writeFileSync(conf, `directories.tokendir = ${join(folder, 'tokens')}\nlog.level = ERROR\n`)
  const env = { ...process.env, SOFTHSM2_CONF: conf }
  const run = (args: string[]) => execFileSync('softhsm2-util', args, { env, stdio: 'pipe' })
  run(['--init-token', '--free', '--label', 'baori', '--so-pin', '12345678', '--pin', PIN])
  if (!withKey) return conf
  const key = join(folder, 'key.pem')
  execFileSync(
    'openssl',
    ['genpkey', '-algorithm', 'EC', '-pkeyopt', 'ec_paramgen_curve:P-256', '-out', key],
    { stdio: 'pipe' },
  )
  run(['--import', key, '--token', 'baori', '--label', 'sign', '--id', '02', '--pin', PIN])
  return conf
}

/**
 * A stand-in for pinentry that greets, writes down what it was started with and what it was told, and answers GETPIN.
 * On BYE or the end of its input it writes down the environment and arguments of the helper, which knows the PIN then.
 */
function pinentry(folder: string, name: string, answer: string): string {
  const file = join(folder, name)
  const seen = join(folder, `${name}.seen`)
  writeFileSync(
    file,
    `#!/bin/sh
{ echo "arguments: $*"; tr '\\0' '\\n' < /proc/$$/environ; } > '${seen}'
echo 'OK ready'
while read -r word rest; do
  echo "$word $rest" >> '${seen}'
  case $word in GETPIN) ${answer} ;; *) echo OK ;; esac
done
{ tr '\\0' '\\n' < /proc/$PPID/environ; tr '\\0' ' ' < /proc/$PPID/cmdline; } > '${seen}.helper'
`,
    { mode: 0o755 },
  )
  return file
}

export interface SoftHsm {
  readonly acting: (person: 'confirms' | 'cancels' | 'waits' | 'fails') => Acting
  readonly empty: Acting
  readonly folder: string
}

/** Two tokens and the people who answer for them. */
export function softHsm(folder: string): SoftHsm {
  const library = libraries.find((file) => existsSync(file)) ?? ''
  const conf = token(join(folder, 'full'), true)
  const people = {
    confirms: pinentry(folder, 'confirms', `echo 'D ${PIN}'; echo OK`),
    cancels: pinentry(folder, 'cancels', "echo 'ERR 83886179 Operation cancelled'"),
    waits: pinentry(folder, 'waits', 'exec sleep 30'),
    fails: '/nonexistent/pinentry',
  }
  const around = (file: string) => ({
    BAORI_TEST_PKCS11: library,
    SOFTHSM2_CONF: file,
    DISPLAY: ':7',
    XDG_RUNTIME_DIR: folder,
    HOME: join(folder, 'home'),
  })
  return {
    acting: (person) => ({ ...around(conf), BAORI_TEST_PINENTRY: people[person] }),
    empty: around(token(join(folder, 'empty'), false)),
    folder,
  }
}
