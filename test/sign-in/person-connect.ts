import assert from 'node:assert/strict'
import { spawn, type ChildProcess } from 'node:child_process'

import { bin } from '../cli-harness.js'

/** Who signs in, to which connection, through which running guard, from which project. */
export interface PersonConnect {
  readonly root: string
  readonly url: string
  readonly connection: string
  readonly actor: string
  readonly key: string
}

/** Waits for the line baori connect prints the sign-in address on, and gives the link in it. */
function addressFrom(child: ChildProcess, connection: string): Promise<string> {
  const line = new RegExp(`sign in to ${connection}: (\\S+)`, 'u')
  return new Promise((resolve, reject) => {
    let said = ''
    child.stdout?.setEncoding('utf8')
    child.stdout?.on('data', (chunk: string) => {
      said += chunk
      const found = line.exec(said)?.[1]
      if (found !== undefined) resolve(new URL(found).searchParams.get('link') ?? '')
    })
    child.once('exit', (code) => {
      reject(new Error(`baori connect stopped with ${String(code)} before an address: ${said}`))
    })
  })
}

/**
 * Runs baori connect for a person while the guard holds the store, and signs them in on the guard's
 * fakes page, as the person would by opening the printed address.
 */
export async function connectPerson(person: PersonConnect): Promise<void> {
  const { root, url, connection, actor, key } = person
  const args = [bin, 'connect', connection, '--as', actor, '--url', url, '--key', key]
  const child = spawn(process.execPath, args, { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] })
  const exited = new Promise<number | null>((resolve) => child.once('exit', resolve))
  const link = await addressFrom(child, connection)
  const start = await fetch(`${url}/sign-in/start`, {
    method: 'POST',
    body: new URLSearchParams({ link }),
    redirect: 'manual',
  })
  const location = new URL(start.headers.get('location') ?? '', url)
  const back = await fetch(`${url}${location.pathname}${location.search}`)
  assert.match(await back.text(), /signed in/iu)
  assert.equal(await exited, 0)
}
