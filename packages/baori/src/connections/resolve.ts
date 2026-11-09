import { connectionUnreachable } from '../errors/config/grants.js'

type Resolver = (name: string) => unknown

const seam: { resolver: Resolver | undefined } = { resolver: undefined }

/** Sets how this.connection() resolves a name; the worker sets it once its fakes are loaded. */
export function setResolver(resolver: Resolver | undefined): void {
  seam.resolver = resolver
}

/** The client a connection name reaches, or a stated refusal outside a running worker. */
export function resolveConnection(name: string): unknown {
  if (seam.resolver === undefined) {
    throw connectionUnreachable(name, 'is called outside a running tool, so it reaches nothing')
  }
  return seam.resolver(name)
}
