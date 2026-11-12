import js from '@eslint/js'
import { defineConfig } from 'eslint/config'

export default defineConfig(
  { ignores: ['**/dist/**'] },
  js.configs.recommended,
  { rules: { eqeqeq: 'error' } },
)
