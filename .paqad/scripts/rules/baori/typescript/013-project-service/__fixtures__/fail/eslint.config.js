import tseslint from 'typescript-eslint'

export default tseslint.config(tseslint.configs.strictTypeChecked, {
  languageOptions: {
    parserOptions: {
      project: './tsconfig.lint.json',
      tsconfigRootDir: import.meta.dirname,
    },
  },
})
