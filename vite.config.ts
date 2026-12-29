import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// In development, proxy /api to the Go rate engine started by scripts/dev.sh or
// scripts/dev.bat. When the engine is not running the proxy returns an error and
// the app falls back to in-browser calculation.
const rateEnginePort = process.env.RATE_ENGINE_PORT ?? '8081'
const gatewayPort = process.env.LANDED_QUOTE_GATEWAY_PORT ?? '8085'

// GitHub Pages serves the app under /caribbean-skybox-calc/; local and Docker builds stay at /.
export default defineConfig({
  base: process.env.GITHUB_PAGES === 'true' ? '/caribbean-skybox-calc/' : '/',
  plugins: [react()],
  server: {
    proxy: {
      '/gateway': {
        target: 'http://localhost:' + gatewayPort,
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/gateway/, ''),
      },
      '/api': {
        target: `http://localhost:${rateEnginePort}`,
        changeOrigin: true,
      },
    },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts', 'src/**/*.test.tsx'],
  },
})
