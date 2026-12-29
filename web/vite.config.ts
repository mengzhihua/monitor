import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// Build output is embedded into the Go binary (core/internal/api/ui/dist).
export default defineConfig({
  plugins: [vue()],
  // A proxy can prefix links in HTML, but cannot see the URLs Vite builds
  // at runtime. Resolve lazy scripts and styles beside their importing JS.
  experimental: {
    renderBuiltUrl(_filename, { hostType }) {
      if (hostType === 'js') return { relative: true }
    },
  },
  build: {
    outDir: '../core/internal/api/ui/dist',
    emptyOutDir: false,
  },
  server: {
    proxy: {
      '/api': { target: 'http://127.0.0.1:19999', ws: true, changeOrigin: true },
      '/metrics': 'http://127.0.0.1:19999',
      // The dev server's SPA fallback would otherwise return index.html for
      // /debug/pprof/heap instead of the heap profile.
      '/debug/pprof': { target: 'http://127.0.0.1:19999', changeOrigin: true },
    },
  },
})
