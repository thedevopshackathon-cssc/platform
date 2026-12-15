# The real work lives in package scripts so CI and laptops run the same thing.
# On Windows without make, run the pnpm command on the right-hand side directly.

.PHONY: install check lint test build dev-site

install:
	pnpm install --frozen-lockfile

check:
	pnpm check

lint:
	pnpm lint

test:
	pnpm test

build:
	pnpm build

dev-site:
	pnpm dev:site
