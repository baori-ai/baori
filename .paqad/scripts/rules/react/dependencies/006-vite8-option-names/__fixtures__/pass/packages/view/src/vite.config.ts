import { defineConfig } from 'vite'

// Vite 7 used rollupOptions and esbuild: options; Vite 8 does not.
export default defineConfig({
  oxc: { jsx: { runtime: 'automatic' } },
  build: { rolldownOptions: { output: {} }, sourcemap: true },
})
