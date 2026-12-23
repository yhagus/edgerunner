import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

// Unit tests cover framework-free logic, so they run in plain Node. Screens
// are tested end to end, see e2e/.
export default defineConfig({
  resolve: { alias: { '~': fileURLToPath(new URL('./app', import.meta.url)) } },
  test: { include: ['test/unit/**/*.test.ts'] },
})
