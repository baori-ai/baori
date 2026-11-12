import reactHooks from 'eslint-plugin-react-hooks'

export default [
  {
    files: ['packages/server/**/*.ts'],
    ...reactHooks.configs.flat.recommended,
  },
]
