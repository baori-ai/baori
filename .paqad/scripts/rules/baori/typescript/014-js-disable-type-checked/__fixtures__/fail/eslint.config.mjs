import tseslint from 'typescript-eslint'

export default [
  ...tseslint.configs.recommendedTypeChecked,
  { rules: { 'no-var': 'error' } },
  { ignores: ['**/dist/**'] },
]
