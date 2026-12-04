// The tarball half of npm run contract:pack: the files a package ships and a gzipped tar of them that is the same
// bytes on every machine, with a fixed mtime, owner and mode, sorted entries and the gzip OS byte set to unknown.
import { Buffer } from 'node:buffer'
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import process from 'node:process'
import { gzipSync } from 'node:zlib'

const MTIME = 499162500
const BLOCK = 512
// A generator writes <file>.<pid>.next and renames it over the output, so a pack beside it leaves the half file out.
const LEFT_OUT = /(^|\/)(node_modules|\.DS_Store)(\/|$)|\.tsbuildinfo$|\.\d+\.next$/
const ALWAYS = /^(package\.json|readme(\.md)?|license(\.md)?)$/i

const walk = (root, path) => {
  const full = join(root, path)
  if (!statSync(full).isDirectory()) return [path]
  return readdirSync(full).flatMap((name) => walk(root, path === '' ? name : `${path}/${name}`))
}

/** The files a package ships: package.json, its readme and license, and every entry of its files list, sorted. */
const packageFiles = (dir) => {
  const manifest = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  const top = readdirSync(dir).filter((name) => ALWAYS.test(name))
  const listed = (manifest.files ?? []).flatMap((entry) => {
    if (!existsSync(join(dir, entry))) {
      throw new Error(
        `${relative(process.cwd(), join(dir, entry))} is missing: build the package first`,
      )
    }
    return walk(dir, entry.replace(/\/$/, ''))
  })
  const files = [...new Set([...top, ...listed])].filter((file) => !LEFT_OUT.test(file))
  return files.sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))
}

const octal = (value, width) => value.toString(8).padStart(width - 1, '0') + '\0'

const header = (path, size) => {
  const block = Buffer.alloc(BLOCK)
  let name = path
  let prefix = ''
  if (Buffer.byteLength(name) > 100) {
    const cut = path.lastIndexOf('/', 155)
    prefix = path.slice(0, cut)
    name = path.slice(cut + 1)
  }
  block.write(name, 0, 100, 'utf8')
  block.write(octal(0o644, 8), 100, 'ascii')
  block.write(octal(0, 8), 108, 'ascii')
  block.write(octal(0, 8), 116, 'ascii')
  block.write(octal(size, 12), 124, 'ascii')
  block.write(octal(MTIME, 12), 136, 'ascii')
  block.write('        ', 148, 'ascii')
  block.write('0', 156, 'ascii')
  block.write('ustar\0', 257, 'ascii')
  block.write('00', 263, 'ascii')
  block.write(prefix, 345, 155, 'utf8')
  let sum = 0
  for (const byte of block) sum += byte
  block.write(octal(sum, 7) + ' ', 148, 'ascii')
  return block
}

/** A gzipped tar of the package under package/, with a fixed mtime, owner and mode and its entries sorted. */
export const tarball = (dir) => {
  const parts = packageFiles(dir).flatMap((file) => {
    const body = readFileSync(join(dir, file))
    const padding = Buffer.alloc((BLOCK - (body.length % BLOCK)) % BLOCK)
    return [header(`package/${file}`, body.length), body, padding]
  })
  const gz = gzipSync(Buffer.concat([...parts, Buffer.alloc(BLOCK * 2)]), { level: 9 })
  gz.writeUInt32LE(0, 4)
  gz[9] = 255
  return gz
}
