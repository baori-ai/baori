import { registerHooks } from 'node:module'

const named = (specifier: string): boolean =>
  specifier.endsWith('.js') && (specifier.startsWith('.') || specifier.includes('/app/'))

registerHooks({
  resolve(specifier, context, nextResolve) {
    try {
      return nextResolve(specifier, context)
    } catch (error) {
      if (!named(specifier)) throw error
      try {
        return nextResolve(`${specifier.slice(0, -3)}.ts`, context)
      } catch {
        throw error
      }
    }
  },
})
