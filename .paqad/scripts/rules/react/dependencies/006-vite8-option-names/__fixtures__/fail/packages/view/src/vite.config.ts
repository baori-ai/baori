import { defineConfig } from 'vite'

export default defineConfig({
  esbuild: { jsx: 'automatic' },
  build: {
    minify: 'esbuild',
    cssMinify: 'esbuild',
    rollupOptions: { output: { manualChunks: {} } },
  },
})
