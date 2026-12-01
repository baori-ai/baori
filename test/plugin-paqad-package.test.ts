// The build input: the paqad-ai npm tarball checked against the pin, unpacked safely, with no stand-in, no optional
// engine and a tool list under the MCP tool standard. Tarballs are made here from the stand-in package folder; the
// hostile ones are written header by header so every host's tar sees the same bytes.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, describe, test } from 'node:test'
import { gzipSync } from 'node:zlib'

interface Pin {
  version: string
  integrity?: string
  fingerprint: string
}
type Checked = Record<'packageDir' | 'dir' | 'version' | 'fingerprint' | 'integrity', string>
type Input = Partial<Record<'tarball' | 'paqadDir' | 'workDir', string>> & { standIn?: boolean }
interface ReleaseApi {
  treeFingerprint(dir: string): string
  integrityOf(tarball: string): string
  checkPackage(options: Input & { pin: Pin }): Promise<Checked>
  toolProblems(toolList?: string[]): Promise<string[]>
  engineProblems(dir: string): string[]
}
type UnpackApi = Record<'unpackTarball', (tarballPath: string, destDir: string) => Promise<string>>

// The build modules are plain .mjs with no declarations: imported through a path value and typed here.
const buildDir = '../plugins/build'
const release = (await import(`${buildDir}/release.mjs`)) as ReleaseApi
const unpack = (await import(`${buildDir}/unpack.mjs`)) as UnpackApi
const { PluginBuildError } = (await import(`${buildDir}/common.mjs`)) as {
  PluginBuildError: new (message: string) => Error
}

const fixture = join(import.meta.dirname, '__fixtures__/paqad-package')
const scratch = mkdtempSync(join(tmpdir(), 'paqad-package-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const fresh = (name: string): string => mkdtempSync(join(scratch, `${name}-`))

/** A copy of the stand-in package as <parent>/package, changed by edit. */
function packageCopy(edit: (dir: string) => void = () => undefined): string {
  const parent = fresh('src')
  const dir = join(parent, 'package')
  cpSync(fixture, dir, { recursive: true })
  edit(dir)
  return parent
}

/** A tarball of <parent>/package made with the system tar, as npm pack lays it out. */
function tarOf(parent: string): string {
  const tarball = join(fresh('tgz'), 'paqad-ai.tgz')
  execFileSync('tar', ['-czf', tarball, '-C', parent, 'package'], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  return tarball
}

const versionIn = (dir: string): string =>
  (JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')) as { version: string }).version

const pinOf = (tarball: string, parent: string): Pin => ({
  version: versionIn(join(parent, 'package')),
  integrity: release.integrityOf(tarball),
  fingerprint: release.treeFingerprint(join(parent, 'package')),
})

/** A good stand-in tarball and the pin that matches it. */
function pinned(edit?: (dir: string) => void): { tarball: string; pin: Pin } {
  const parent = packageCopy(edit)
  const tarball = tarOf(parent)
  return { tarball, pin: pinOf(tarball, parent) }
}

/** Refuses with a PluginBuildError whose message is a sentence matching the pattern. */
async function refuses(run: () => Promise<unknown>, pattern: RegExp): Promise<string> {
  try {
    await run()
  } catch (error) {
    assert.ok(error instanceof PluginBuildError, `not a build refusal: ${String(error)}`)
    assert.match(error.message, pattern)
    assert.match(error.message, /\.$/, 'the refusal ends as a sentence')
    return error.message
  }
  assert.fail('the build accepted what it must refuse')
}

/** One ustar header and body; type is the tar type flag, link the target of a link entry. */
function entry(name: string, type: string, { body = '', link = '' } = {}): Buffer {
  const header = Buffer.alloc(512)
  header.write(name, 0, 100, 'utf8')
  header.write('0000644\0', 100)
  header.write('0000000\0', 108)
  header.write('0000000\0', 116)
  header.write(`${Buffer.byteLength(body).toString(8).padStart(11, '0')}\0`, 124)
  header.write('00000000000\0', 136)
  header.write('        ', 148)
  header.write(type, 156)
  header.write(link, 157, 100, 'utf8')
  header.write('ustar\0', 257)
  header.write('00', 263)
  const sum = header.reduce((total, byte) => total + byte, 0)
  header.write(`${sum.toString(8).padStart(6, '0')}\0 `, 148)
  const data = Buffer.alloc(Math.ceil(Buffer.byteLength(body) / 512) * 512)
  data.write(body)
  return Buffer.concat([header, data])
}

/** A gzipped tarball of a package.json and one hostile entry. */
function hostile(bad: Buffer): string {
  const manifest = JSON.stringify({ name: 'paqad-ai', version: '0.0.0-stand-in' })
  const bytes = Buffer.concat([
    entry('package/', '5'),
    entry('package/package.json', '0', { body: manifest }),
    bad,
    Buffer.alloc(1024),
  ])
  const tarball = join(fresh('hostile'), 'paqad-ai.tgz')
  writeFileSync(tarball, gzipSync(bytes))
  return tarball
}

void describe('checkPackage accepts the pinned package (@obligation AC-1)', () => {
  void test('AC-1: a tarball matching the pinned integrity, name, version and fingerprint gives its folder', async () => {
    const { tarball, pin } = pinned()
    const workDir = fresh('work')
    const got = await release.checkPackage({ tarball, pin, standIn: true, workDir })
    assert.equal(got.packageDir, join(workDir, 'package'))
    assert.equal(got.dir, got.packageDir)
    assert.equal(got.version, '0.0.0-stand-in')
    assert.equal(got.fingerprint, pin.fingerprint)
    assert.equal(got.integrity, pin.integrity)
    assert.match(got.integrity, /^sha512-[A-Za-z0-9+/]+=*$/)
    assert.equal(release.treeFingerprint(got.packageDir), pin.fingerprint)
    assert.ok(existsSync(join(got.packageDir, 'runtime/claude-plugin/hooks.json')))
  })

  void test('AC-1: the integrity is the sha512 of the tarball bytes, computed locally', () => {
    const { tarball, pin } = pinned()
    const sha = createHash('sha512').update(readFileSync(tarball)).digest('base64')
    assert.equal(pin.integrity, `sha512-${sha}`)
  })

  void test('AC-1: the unpacked package folder is accepted with the same pin', async () => {
    const parent = packageCopy()
    const pin = {
      version: '0.0.0-stand-in',
      fingerprint: release.treeFingerprint(join(parent, 'package')),
    }
    const got = await release.checkPackage({
      paqadDir: join(parent, 'package'),
      pin,
      standIn: true,
    })
    assert.equal(got.version, '0.0.0-stand-in')
  })

  void test('AC-1: a package that is not paqad-ai or not the pinned version is refused', async () => {
    const renamed = pinned((dir) => {
      writeFileSync(
        join(dir, 'package.json'),
        JSON.stringify({ name: 'other', version: '0.0.0-stand-in' }),
      )
    })
    await refuses(
      () => release.checkPackage({ ...renamed, standIn: true, workDir: fresh('work') }),
      /not paqad-ai/,
    )
    const { tarball, pin } = pinned()
    await refuses(
      () =>
        release.checkPackage({
          tarball,
          pin: { ...pin, version: '9.9.9' },
          standIn: true,
          workDir: fresh('work'),
        }),
      /the pin is 9\.9\.9\. Fetch paqad-ai@9\.9\.9\./,
    )
  })
})

void describe('checkPackage refuses a stand-in (@obligation AC-2)', () => {
  void test('AC-2: a package holding stand-in.txt is refused without the test-only standIn option', async () => {
    const { tarball, pin } = pinned()
    const message = await refuses(
      () => release.checkPackage({ tarball, pin, workDir: fresh('work') }),
      /stand-in/,
    )
    assert.match(message, /real paqad-ai package/)
  })
})

void describe('checkPackage refuses bytes or a tree off the pin (@obligation AC-3)', () => {
  void test('AC-3: tarball bytes that differ from the pinned integrity are refused before unpacking', async () => {
    const { tarball, pin } = pinned()
    const other = pinned((dir) => {
      writeFileSync(join(dir, 'extra.txt'), 'changed\n')
    })
    const workDir = fresh('work')
    await refuses(
      () => release.checkPackage({ tarball: other.tarball, pin, standIn: true, workDir }),
      /is not the pinned integrity .*Fetch paqad-ai@0\.0\.0-stand-in again/,
    )
    assert.deepEqual(readdirSync(workDir), [], 'nothing was unpacked from unverified bytes')
    await refuses(
      () => release.checkPackage({ tarball, pin: { ...pin, integrity: '' }, standIn: true }),
      /no integrity/,
    )
  })

  void test('AC-3: a tree that differs from the pinned fingerprint is refused', async () => {
    const { tarball, pin } = pinned()
    await refuses(
      () =>
        release.checkPackage({
          tarball,
          pin: { ...pin, fingerprint: `sha256:${'0'.repeat(64)}` },
          standIn: true,
          workDir: fresh('work'),
        }),
      /fingerprint .* is not the pin .*Fetch paqad-ai@0\.0\.0-stand-in again/,
    )
  })

  void test('AC-3: an empty pin is refused naming the pin file', async () => {
    const { tarball } = pinned()
    await refuses(
      () => release.checkPackage({ tarball, pin: { version: '', fingerprint: '' }, standIn: true }),
      /plugins\/baori\/paqad-pin\.json/,
    )
  })
})

void describe('the tool list keeps the MCP tool standard (@obligation AC-4)', () => {
  void test('AC-4: a stand-in tool list with a product-prefixed name fails naming the tool', async () => {
    const problems = await release.toolProblems(['project_status', 'paqad_stage_read'])
    assert.equal(problems.length, 1)
    assert.match(problems[0] ?? '', /name-shape paqad_stage_read/)
  })

  void test("AC-4: Baori's own tool list passes", async () => {
    assert.deepEqual(await release.toolProblems(), [])
  })
})

void describe('the tarball is unpacked safely (@obligation AC-21)', () => {
  const cases: [string, Buffer, RegExp][] = [
    ['an absolute path', entry('/tmp/paqad-evil.txt', '0', { body: 'x' }), /absolute path/],
    ['a ".." segment', entry('package/../../paqad-evil.txt', '0', { body: 'x' }), /"\.\." segment/],
    ['a symlink', entry('package/evil', '2', { link: '/etc/passwd' }), /is a symlink/],
    ['a hard link', entry('package/evil', '1', { link: 'package/package.json' }), /is a hard link/],
  ]
  for (const [what, bad, pattern] of cases)
    void test(`AC-21: a tarball with ${what} is refused and nothing is unpacked`, async () => {
      const dest = fresh('dest')
      await refuses(() => unpack.unpackTarball(hostile(bad), dest), pattern)
      assert.deepEqual(readdirSync(dest), [])
    })

  void test('AC-21: a tarball made by the system tar with a real symlink is refused', async () => {
    const parent = packageCopy((dir) => {
      execFileSync('ln', ['-s', '/etc/hosts', join(dir, 'link')])
    })
    await refuses(() => unpack.unpackTarball(tarOf(parent), fresh('dest')), /is a symlink/)
  })

  void test('AC-21: unpacking runs no package script and installs no dependency', async () => {
    const marker = join(scratch, 'script-ran')
    const { tarball, pin } = pinned((dir) => {
      const manifest = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')) as object
      const run = `node -e "require('fs').writeFileSync('${marker}', 'ran')"`
      const scripts = { preinstall: run, install: run, postinstall: run, prepare: run }
      writeFileSync(
        join(dir, 'package.json'),
        JSON.stringify({ ...manifest, scripts, dependencies: { 'left-pad': '1.3.0' } }),
      )
    })
    const got = await release.checkPackage({ tarball, pin, standIn: true, workDir: fresh('work') })
    assert.equal(existsSync(marker), false, 'no package script ran')
    assert.equal(
      existsSync(join(got.packageDir, 'node_modules')),
      false,
      'no dependency was installed',
    )
  })
})

void describe('the bundle carries no optional engine (@obligation AC-22)', () => {
  void test('AC-22: a package holding node_modules/@huggingface/transformers is refused naming the engine', async () => {
    const { tarball, pin } = pinned((dir) => {
      mkdirSync(join(dir, 'node_modules/@huggingface/transformers'), { recursive: true })
      writeFileSync(join(dir, 'node_modules/@huggingface/transformers/package.json'), '{}')
    })
    await refuses(
      () => release.checkPackage({ tarball, pin, standIn: true, workDir: fresh('work') }),
      /carries @huggingface\/transformers\. .*installs it on demand/,
    )
  })

  void test('AC-22: a package naming openai in its bundled dependencies is refused naming the engine', async () => {
    const { tarball, pin } = pinned((dir) => {
      const manifest = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')) as object
      writeFileSync(
        join(dir, 'package.json'),
        JSON.stringify({ ...manifest, bundledDependencies: ['openai'] }),
      )
    })
    await refuses(
      () => release.checkPackage({ tarball, pin, standIn: true, workDir: fresh('work') }),
      /carries openai\./,
    )
  })

  void test('AC-22: an output folder with an engine deep in node_modules is named, a clean one is not', () => {
    const out = fresh('out')
    assert.deepEqual(release.engineProblems(out), [])
    mkdirSync(join(out, 'runtime/baori/node_modules/openai'), { recursive: true })
    assert.deepEqual(release.engineProblems(out), ['openai'])
    assert.deepEqual(release.engineProblems(fixture), [])
  })
})
