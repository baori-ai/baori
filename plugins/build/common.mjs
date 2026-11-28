// Shared helpers of the plugin build (scripts/plugin-build.mjs). Build time only: none of this ships in the plugin.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { pathToFileURL } from 'node:url'

export const ROOT = join(import.meta.dirname, '../..')
export const SOURCE = join(ROOT, 'plugins/baori')

export class PluginBuildError extends Error {}

export const refuse = (text) => {
  throw new PluginBuildError(text)
}

export const readJson = (file) => JSON.parse(readFileSync(file, 'utf8'))

/** Every file under a folder, relative with forward slashes. */
export const listFiles = (dir, base = dir) =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    return entry.isDirectory()
      ? listFiles(path, base)
      : [relative(base, path).split('\\').join('/')]
  })

/** The built @baori/mcp package: its tool standard and conformance check. */
export async function standard() {
  const index = join(ROOT, 'packages/mcp/dist/index.js')
  if (!existsSync(index))
    refuse('The MCP package is not built. Run npm run build, then build the plugin.')
  return import(pathToFileURL(index).href)
}
