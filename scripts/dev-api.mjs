// Starts the Go api for local development with throwaway settings.
// Needs a PostgreSQL: run `docker compose -f infra/docker-compose.dev.yml up -d` (database on port 55432), or set HK_DEV_DATABASE_URL.
// Only HK_DEV_* variables are read, so settings of other projects on this machine can never leak in.
import { spawn } from 'node:child_process';
import { resolve } from 'node:path';

const environment = {
  ...process.env,
  HK_DATABASE_URL: process.env.HK_DEV_DATABASE_URL ?? 'postgres://postgres:x@localhost:55432/hk_dev?sslmode=disable',
  HK_SESSION_SECRET: 'development-only-secret-0123456789abcdef',
  HK_ADMIN_EMAIL: 'admin@example.test',
  HK_ADMIN_PASSWORD: 'dev-admin-password',
  HK_LISTEN_ADDR: ':8787',
};

const child = spawn('go', ['run', './cmd/api'], {
  cwd: resolve(import.meta.dirname, '../services/api'),
  env: environment,
  stdio: 'inherit',
});

child.on('exit', (code) => process.exit(code ?? 0));
for (const signal of ['SIGINT', 'SIGTERM'])
{
  process.on(signal, () => child.kill(signal));
}
