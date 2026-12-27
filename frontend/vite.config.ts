import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The dev server passes API calls on to the backend, so the browser sees one
// site, the same as in production.
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/auth': 'http://localhost:8080',
    },
  },
})
