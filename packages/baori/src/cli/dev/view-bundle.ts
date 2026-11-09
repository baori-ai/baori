import { dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

/** The folder of the built view through the package's own export, or none: the guard then says how to build it. */
export function viewBundle(
  resolve: (name: string) => string = (name) => import.meta.resolve(name),
): string | undefined {
  try {
    return dirname(fileURLToPath(resolve('@baori/view/static/index.html')))
  } catch {
    return undefined
  }
}

/** The --view part of the guard start: the bundle folder, or nothing when it is not built. */
export function viewPart(): { readonly view?: string } {
  const view = viewBundle()
  return view === undefined ? {} : { view }
}
