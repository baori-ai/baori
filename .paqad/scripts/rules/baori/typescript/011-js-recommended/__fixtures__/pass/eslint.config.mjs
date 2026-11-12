import eslintJs from '@eslint/js'

export default [
  { ignores: ['**/build/**'] },
  eslintJs.configs['recommended'],
  { rules: { 'no-var': 'error' } },
]
