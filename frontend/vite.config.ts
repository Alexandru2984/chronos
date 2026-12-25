import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// The dev and preview servers proxy the API so the browser sees one origin,
// exactly as it does behind nginx in production.
const target = process.env.CHRONOS_API_TARGET ?? 'http://127.0.0.1:8080';
const proxy = { '/api': { target }, '/healthz': { target }, '/readyz': { target } };

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: { proxy },
  preview: { proxy },
  build: { chunkSizeWarningLimit: 600 },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    restoreMocks: true,
  },
});
