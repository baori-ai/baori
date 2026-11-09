import { BuildError } from '../BuildError.js'

export function doctorNoBuild(): BuildError {
  return new BuildError(
    'doctor-no-build',
    'There is no .baori/connections.json yet. Run baori build, then baori doctor.',
  )
}

export function doctorBadFile(file: string): BuildError {
  return new BuildError(
    'doctor-bad-file',
    `${file} is not a file baori doctor can read. Run baori build to write it again.`,
  )
}
