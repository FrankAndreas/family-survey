/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Forward API calls to the backend (in Docker, nginx does this), so the family hub's login cookie is the page's own:
// port 8000 in development, API_PROXY in the browser tests
export default defineConfig({
  plugins: [react()],
  // The static-markup tests run in Node (they stub the browser themselves); a test that renders into a DOM says
  // `// @vitest-environment jsdom` in its first line
  test: { setupFiles: ['./src/testSetup.ts'] },
  server: { proxy: { '/api': process.env.API_PROXY || 'http://localhost:8000' } },
})
