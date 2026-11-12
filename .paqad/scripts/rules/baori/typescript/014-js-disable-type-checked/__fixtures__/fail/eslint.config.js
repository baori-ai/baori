import { defineConfig } from 'eslint/config'
import tseslint from 'typescript-eslint'

export default defineConfig(tseslint.configs.strictTypeChecked, {
  files: ['scripts/**/*.js'],
  extends: [tseslint.configs.disableTypeChecked],
})
