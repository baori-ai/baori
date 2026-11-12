import * as hooks from 'eslint-plugin-react-hooks'

export default [
  { ignores: ['**/dist/**'] },
  hooks.configs['recommended-latest'],
  { rules: { 'no-var': 'error' } },
]
