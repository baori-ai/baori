import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

import { PublishRefusal, refuseOlder } from './git.mjs'

const FORMULA_FILE = 'Formula/baori.rb'

const formula = ({
  version,
  sha256,
  description,
  homepage,
  license,
  leastNode,
}) => `class Baori < Formula
  desc "${description}"
  homepage "${homepage}"
  url "https://registry.npmjs.org/baori/-/baori-${version}.tgz"
  sha256 "${sha256}"
  license "${license}"

  depends_on "node"

  def install
    node = Formula["node"].any_installed_version || Formula["node"].version
    if node.to_s.to_i < ${leastNode}
      odie "Baori needs Node ${leastNode} or later and Homebrew has #{node}: run brew upgrade node, then try again."
    end
    system "npm", "install", *std_npm_args
    bin.install_symlink libexec.glob("bin/*")
  end

  test do
    assert_match "Run baori create", shell_output("#{bin}/baori 2>&1", 1)
  end
end
`

/** The formula as the one file to change, for pushFiles. A tap that holds a newer one is left as it is. */
export const formulaEdit = (text, version) => (read) => {
  const there = /baori-(\d+\.\d+\.\d+)\.tgz/u.exec(read(FORMULA_FILE) ?? '')?.[1]
  refuseOlder(there, version, 'The formula')
  return { [FORMULA_FILE]: text }
}

const packageIn = (tarball) =>
  JSON.parse(execFileSync('tar', ['-xOzf', tarball, 'package/package.json'], { encoding: 'utf8' }))

/** The first number of an engines range such as >=26, which is the least Node Baori runs on. */
const leastNodeOf = (engines) => {
  const least = /^>=\s*(\d+)/u.exec(engines?.node ?? '')?.[1]
  if (least === undefined)
    throw new PublishRefusal(
      'The package names no least Node. Set engines.node to a range such as >=26.',
    )
  return Number(least)
}

/**
 * The formula of a released baori, made from the very tarball npm gives. integrity is what the registry says of it, and
 * sha256 what somebody expects: bytes that are neither are refused, so a formula never pins the wrong file.
 */
export function formulaOf({ tarball, version, integrity, sha256: wanted, description }) {
  const bytes = readFileSync(tarball)
  const sha256 = createHash('sha256').update(bytes).digest('hex')
  const sha512 = `sha512-${createHash('sha512').update(bytes).digest('base64')}`
  if (wanted !== undefined && wanted !== sha256)
    throw new PublishRefusal(
      `The tarball's sha256 is ${sha256}, not ${wanted}. Fetch the released one again.`,
    )
  if (integrity !== undefined && integrity !== sha512)
    throw new PublishRefusal(
      `The tarball's sha512 is not the one npm names. Fetch baori@${version} again.`,
    )
  const { name, version: packed, license, engines } = packageIn(tarball)
  if (name !== 'baori' || packed !== version)
    throw new PublishRefusal(`The tarball holds ${name}@${packed}, not baori@${version}.`)
  const homepage = 'https://github.com/baori-ai/baori'
  return formula({
    version,
    sha256,
    description,
    homepage,
    license,
    leastNode: leastNodeOf(engines),
  })
}
