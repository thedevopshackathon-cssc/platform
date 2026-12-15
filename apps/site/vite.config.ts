import { resolve } from 'node:path';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { hackathonPlugin } from './vite/hackathon-plugin.ts';

const repoRoot = resolve(import.meta.dirname, '../..');

export default defineConfig({
  // GitHub Pages serves a project site under /<repo>/. CI sets SITE_BASE for that.
  base: process.env.SITE_BASE ?? '/',
  plugins: [react(), hackathonPlugin({ repoRoot })],
  // The shared packages are TypeScript source, so the server render must bundle them.
  ssr: { noExternal: [/^@hackathon\//] },
  server: { fs: { allow: [repoRoot] } },
  build: { target: 'es2022' },
});
