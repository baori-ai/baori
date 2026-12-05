// Lets Node's own TypeScript support load the shipped app/ sources, which import each other as .js the way a
// project compiling them needs: a relative .js import with no .js file beside it loads the .ts file of that name.
// Types are stripped in place, so coverage counts the real lines.
import { existsSync } from 'node:fs'
import { registerHooks } from 'node:module'
import { URL, fileURLToPath } from 'node:url'

registerHooks({
  resolve(specifier, context, next) {
    if (!/^\.\.?\/.*\.js$/u.test(specifier) || context.parentURL === undefined)
      return next(specifier, context)
    const asJs = new URL(specifier, context.parentURL)
    if (existsSync(fileURLToPath(asJs))) return next(specifier, context)
    return next(specifier.replace(/\.js$/u, '.ts'), context)
  },
})
