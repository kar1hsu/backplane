import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { resolve } from 'path'

const adminOrigin = process.env.BACKPLANE_ADMIN_ORIGIN || 'http://127.0.0.1:8081'
const apiOrigin = process.env.BACKPLANE_API_ORIGIN || 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'admin-page-title',
      apply: 'serve',
      // Vite serves its own index during development. Copy the title already
      // escaped by Admin, and allow frontend-only development when it is offline.
      async transformIndexHtml(html) {
        try {
          const response = await fetch(adminOrigin, { signal: AbortSignal.timeout(1000) })
          if (response.ok) {
            const titleTag = /<title>[^<]*<\/title>/
            const title = (await response.text()).match(titleTag)?.[0]
            if (title) return html.replace(titleTag, () => title)
          }
        } catch {
          // Use the title in index.html.
        }
        return html
      },
    },
    AutoImport({
      resolvers: [ElementPlusResolver({ importStyle: false })],
    }),
    Components({
      resolvers: [ElementPlusResolver({ importStyle: false })],
    }),
  ],
  // The global Element Plus stylesheet is loaded in main.ts. Prebundle the
  // resolver's ESM entry so opening the first lazy route does not reload Vite.
  optimizeDeps: { include: ['element-plus/es'] },
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
    },
  },
  server: {
    proxy: {
      '/admin': adminOrigin,
      '/api': apiOrigin,
    },
  },
  build: {
    outDir: 'dist',
  },
})
