import js from '@eslint/js'
import { defineConfig } from 'eslint/config'

export default defineConfig(
  { ignores: ['**/*'] },
  js.configs.recommended,
  {
    rules: { eqeqeq: ['error', 'always', { null: 'ignore' }] },
  },
)
