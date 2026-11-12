import { defineConfig } from 'eslint/config'
import tseslint from 'typescript-eslint'

export default defineConfig(
  { ignores: ['**/dist/**'] },
  tseslint.configs.strictTypeChecked,
  { rules: { eqeqeq: 'error' } },
)
