import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// GitHub Pages serves the app under /caribbean-skybox-calc/; local and Docker builds stay at /.
export default defineConfig({
  base: process.env.GITHUB_PAGES === 'true' ? '/caribbean-skybox-calc/' : '/',
  plugins: [react()],
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts'],
  },
})
