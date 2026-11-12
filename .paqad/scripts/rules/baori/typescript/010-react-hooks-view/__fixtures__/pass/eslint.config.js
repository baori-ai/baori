import js from '@eslint/js'
import reactHooks from 'eslint-plugin-react-hooks'
import { defineConfig } from 'eslint/config'

export default defineConfig(js.configs.recommended, {
  files: ['packages/view/**/*.{ts,tsx}'],
  extends: [reactHooks.configs.flat.recommended],
})
