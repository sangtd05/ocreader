import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  base: '/assets/apps/books/reader/',
  build: {
    outDir: 'reader-dist',
    emptyOutDir: true,
    rollupOptions: {
      input: 'standalone.html'
    }
  }
})
