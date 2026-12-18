import { resolve } from 'node:path';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { appKitPlugin } from '@hackathon/app-kit/vite';

const repoRoot = resolve(import.meta.dirname, '../..');

// In development the API runs on port 8787; the proxy makes it look like the same origin, as it will in production.
export default defineConfig({
  plugins: [react(), appKitPlugin({ repoRoot, title: 'Leaderboard' })],
  server: {
    port: 5175,
    strictPort: true,
    fs: { allow: [repoRoot] },
    proxy: { '/api': { target: 'http://localhost:8787', ws: true, changeOrigin: false } },
  },
  build: { target: 'es2022' },
});
