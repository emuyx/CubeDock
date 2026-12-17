import { fileURLToPath, URL } from 'node:url';
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Local test build of the console UI with the in-memory demo API
// (see src/demoApi.js). Output stays in ignored build/demo and is not
// published; Playwright uses the Vite dev server with demo.html instead.
export default defineConfig({
  plugins: [react()],
  base: './',
  build: {
    outDir: fileURLToPath(new URL('../build/demo', import.meta.url)),
    emptyOutDir: true,
    sourcemap: false,
    chunkSizeWarningLimit: 1600,
    rollupOptions: {
      input: {
        index: fileURLToPath(new URL('./demo.html', import.meta.url)),
      },
    },
  },
});
