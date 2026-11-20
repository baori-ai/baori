import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'

/** A model weight file or a model server found in the build context, with why it was flagged. */
export interface ModelArtifact {
  readonly path: string
  readonly kind: 'weight' | 'server'
  readonly detail: string
}

const alwaysWeight = new Set(['.safetensors', '.gguf', '.ggml', '.onnx', '.npz', '.pb'])
const weightWhenLarge = new Set(['.bin', '.pt', '.pth', '.h5', '.ckpt'])
const largeBytes = 50 * 1024 * 1024
const skipDirs = new Set(['node_modules', '.git', '.baori', 'dist', 'build', '.paqad'])

const serverDeps = [
  'node-llama-cpp',
  'llama.cpp',
  'llama-cpp-python',
  'vllm',
  'ollama',
  'text-generation-inference',
  'localai',
  'llamafile',
  'ctransformers',
  'llama-server',
]

const extensionOf = (name: string): string => {
  const dot = name.lastIndexOf('.')
  return dot === -1 ? '' : name.slice(dot).toLowerCase()
}

/** The weight verdict for one file, or nothing when it is not a weight. */
function weightDetail(name: string, bytes: number): string | undefined {
  const extension = extensionOf(name)
  if (alwaysWeight.has(extension)) return `a ${extension} model weight file`
  if (weightWhenLarge.has(extension) && bytes >= largeBytes) {
    return `a ${String(Math.round(bytes / (1024 * 1024)))} MB ${extension} file, a likely model weight`
  }
  return undefined
}

function walkWeights(root: string, folder: string, found: ModelArtifact[]): void {
  for (const entry of readdirSync(folder, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (skipDirs.has(entry.name)) continue
      walkWeights(root, join(folder, entry.name), found)
      continue
    }
    if (!entry.isFile()) continue
    const full = join(folder, entry.name)
    const detail = weightDetail(entry.name, statSync(full).size)
    if (detail !== undefined) found.push({ path: relative(root, full), kind: 'weight', detail })
  }
}

const readText = (file: string): string => {
  try {
    return readFileSync(file, 'utf8')
  } catch {
    return ''
  }
}

function serverIn(root: string, file: string, found: ModelArtifact[]): void {
  const text = readText(join(root, file)).toLowerCase()
  if (text === '') return
  for (const dep of serverDeps) {
    if (text.includes(dep)) {
      found.push({ path: file, kind: 'server', detail: `names the model server ${dep}` })
    }
  }
}

const manifests = ['package.json', 'go.mod', 'requirements.txt', 'pyproject.toml']

/**
 * Every model weight file or model server in the build context under root (B30: models are reached
 * as connections, never bundled). Weights are flagged by extension, and the ambiguous ones by size;
 * servers by name in the dependency manifests. Returns an empty array for a clean project.
 */
export function findModelArtifacts(root: string): readonly ModelArtifact[] {
  const found: ModelArtifact[] = []
  walkWeights(root, root, found)
  for (const file of manifests) serverIn(root, file, found)
  return found
}
