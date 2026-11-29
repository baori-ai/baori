import { BuildError } from '../BuildError.js'

/** A secret-shaped value in the agent image build context: where and which detector, never the value itself. */
export interface SecretFinding {
  readonly file: string
  readonly line: number
  readonly detector: string
}

/**
 * A secret-shaped value found in a file the agent image would carry. The value is masked and never printed. The
 * sentence names the two fixes: remove the secret, or leave the file out of the image.
 */
export function imageHoldsSecret({ file, line, detector }: SecretFinding): BuildError {
  return new BuildError(
    'deploy-image-secret',
    `The agent image was not built: ${file}, line ${String(line)}, holds a value that looks like a secret (${detector}: [masked]). Remove the secret from the file, or leave the file out of the image, then run baori build again and deploy again.`,
  )
}
