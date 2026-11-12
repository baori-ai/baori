import tseslint from 'typescript-eslint'

export default [
  ...tseslint.configs.recommendedTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: false } },
  },
]
