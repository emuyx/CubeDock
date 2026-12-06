import js from '@eslint/js';
import globals from 'globals';
import reactHooks from 'eslint-plugin-react-hooks';

export default [
  {
    ignores: ['node_modules/**', '../internal/webui/dist/**', '../site/demo-app/**'],
  },
  js.configs.recommended,
  {
    files: ['src/**/*.{js,jsx}'],
    ...reactHooks.configs.flat.recommended,
    languageOptions: {
      ecmaVersion: 'latest',
      sourceType: 'module',
      globals: { ...globals.browser },
      parserOptions: { ecmaFeatures: { jsx: true } },
    },
    rules: {
      ...reactHooks.configs.flat.recommended.rules,
      // JSX-only imports and intentional placeholders are common in this UI.
      // Keep the check visible as a warning instead of failing the build.
      'no-unused-vars': [
        'warn',
        {
          argsIgnorePattern: '^_',
          varsIgnorePattern: '^(_|React)$',
          caughtErrors: 'none',
        },
      ],
      'no-empty': ['warn', { allowEmptyCatch: true }],
      // The console deliberately mirrors server snapshots into local form
      // state inside effects (setup wizard, profile editor, social panel).
      // Refactoring those flows is tracked separately; keep the rule off so
      // the baseline catches real hook violations instead of style churn.
      'react-hooks/set-state-in-effect': 'off',
    },
  },
];
