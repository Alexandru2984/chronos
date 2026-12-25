import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': { target: process.env.CHRONOS_BACKEND_URL ?? 'http://127.0.0.1:8081', changeOrigin: false },
      '/healthz': { target: process.env.CHRONOS_BACKEND_URL ?? 'http://127.0.0.1:8081' },
      '/readyz': { target: process.env.CHRONOS_BACKEND_URL ?? 'http://127.0.0.1:8081' },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    include: ['src/**/*.test.{ts,tsx}'],
  },
});
