import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'

export const PROGRAM = 'baori-presence-helper'
const FOLDER = '/Library/Application Support/Baori'
const SOURCE = 'helpers/presence/mac'
const LEAST_MACOS = '13.0'

const quiet = (command, args) =>
  execFileSync(command, args, {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })

const built = ({ root, scratch, product, processor }) => {
  const args = ['--package-path', join(root, SOURCE), '--scratch-path', join(scratch, processor)]
  args.push('-c', 'release', '--product', product)
  args.push('--triple', `${processor}-apple-macosx${LEAST_MACOS}`)
  quiet('swift', ['build', ...args])
  return join(quiet('swift', ['build', ...args, '--show-bin-path']).trim(), product)
}

/** Builds the Mac helper for both processors in one file, or the test build with its software key for this Mac alone. */
export function buildMac({ root, out, testBuild }) {
  const scratch = mkdtempSync(join(tmpdir(), 'presence-mac-'))
  const file = join(out, testBuild ? `${PROGRAM}-testbuild` : PROGRAM)
  try {
    mkdirSync(out, { recursive: true })
    const own = process.arch === 'arm64' ? 'arm64' : 'x86_64'
    const product = testBuild ? `${PROGRAM}-testbuild` : PROGRAM
    const files = (testBuild ? [own] : ['arm64', 'x86_64']).map((processor) =>
      built({ root, scratch, product, processor }),
    )
    if (testBuild) copyFileSync(files[0], file)
    else quiet('lipo', ['-create', ...files, '-output', file])
    return file
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}

/** Makes the installer that puts a helper at its fixed place, owned by root, after the administrator's password. */
export function packMac({ program, out, version }) {
  const stage = mkdtempSync(join(tmpdir(), 'presence-pkg-'))
  try {
    copyFileSync(program, join(stage, PROGRAM))
    execFileSync('chmod', ['755', stage, join(stage, PROGRAM)])
    const file = join(out, `${PROGRAM}-${version}.pkg`)
    const place = ['--install-location', FOLDER, '--ownership', 'recommended']
    quiet('pkgbuild', [
      ...['--root', stage, '--identifier', 'ai.baori.presence-helper', '--version', version],
      ...place,
      file,
    ])
    return file
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}
