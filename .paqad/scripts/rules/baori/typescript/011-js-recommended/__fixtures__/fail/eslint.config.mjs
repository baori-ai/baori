import js from '@eslint/js'

export default [
  { ignores: ['**/dist/**'] },
  { rules: js.configs.recommended.rules.ignored ?? {} },
  { rules: { 'no-var': 'error' } },
]
