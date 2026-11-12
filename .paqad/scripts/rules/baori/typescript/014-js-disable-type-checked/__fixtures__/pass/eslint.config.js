import { defineConfig } from 'eslint/config'
import tseslint from 'typescript-eslint'

export default defineConfig(tseslint.configs.strictTypeChecked, {
  files: ['**/*.js', '**/*.mjs'],
  extends: [tseslint.configs.disableTypeChecked],
})
