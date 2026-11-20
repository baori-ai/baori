import { writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { runTool, type RunTool } from './run-tool.js'

/** What to build: the context folder, the Dockerfile text, and the tag to give the image. */
interface ImageBuildRequest {
  readonly contextDir: string
  readonly dockerfileText: string
  readonly tag: string
}

/** A built image: its tag, its content digest and its size in bytes. */
export interface ImageBuilt {
  readonly tag: string
  readonly digest: string
  readonly bytes: number
}

/** How baori build builds the image. The real one shells docker; a test gives its own. */
export type BuildImage = (request: ImageBuildRequest) => Promise<ImageBuilt>

const dockerfileName = '.baori-image.Dockerfile'

async function inspect(tag: string, run: RunTool): Promise<ImageBuilt> {
  const got = await run('docker', {
    args: ['image', 'inspect', tag, '--format', '{{.Size}}::{{.Id}}'],
  })
  if (got.code !== 0) throw new Error(`reading the built image: ${got.stderr.trim()}`)
  const [size, id] = got.stdout.trim().split('::')
  return { tag, digest: id ?? '', bytes: Number(size ?? 0) }
}

/** Builds the image through a tool runner. The default runs docker; a test gives its own runner. */
export function buildWith(run: RunTool): BuildImage {
  return async (request) => {
    const dockerfile = join(request.contextDir, dockerfileName)
    writeFileSync(dockerfile, request.dockerfileText)
    const built = await run('docker', {
      args: ['build', '-f', dockerfile, '-t', request.tag, request.contextDir],
    })
    if (built.code !== 0) throw new Error(`docker build failed: ${built.stderr.trim()}`)
    return inspect(request.tag, run)
  }
}

/** The real seam: runs docker build in the context, then reads the built image's size and digest. */
export const dockerBuildImage: BuildImage = buildWith(runTool)
