import js from '@eslint/js';
import tseslint from 'typescript-eslint';
import stylistic from '@stylistic/eslint-plugin';
import reactHooks from 'eslint-plugin-react-hooks';
import jsxA11y from 'eslint-plugin-jsx-a11y';
import globals from 'globals';
import { oneParamPerLine } from './eslint-rules.js';

// House code style from docs/BRIEF.md section 0.2, enforced by the linter:
// braces on their own lines, one parameter per line, descriptive names.
export default tseslint.config(
  {
    ignores: [
      '**/dist*/**',
      '**/node_modules/**',
      '**/coverage/**',
      'docs/**',
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['**/*.{ts,tsx,js,mjs}'],
    languageOptions: {
      globals: { ...globals.browser, ...globals.node },
    },
    plugins: {
      '@stylistic': stylistic,
      local: { rules: { 'one-param-per-line': oneParamPerLine } },
    },
    rules: {
      '@stylistic/brace-style': ['error', 'allman', { allowSingleLine: true }],
      'local/one-param-per-line': 'error',
      'id-length': ['error', { min: 2, exceptions: ['x', 'y'], properties: 'never' }],
      'prefer-const': 'error',
      eqeqeq: ['error', 'always'],
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_' },
      ],
    },
  },
  {
    files: ['**/*.tsx'],
    plugins: {
      'react-hooks': reactHooks,
      'jsx-a11y': jsxA11y,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      ...jsxA11y.flatConfigs.recommended.rules,
    },
  },
);
