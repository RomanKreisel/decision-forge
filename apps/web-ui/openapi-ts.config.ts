import { defineConfig } from '@hey-api/openapi-ts';

export default defineConfig({
  input: ['../../dist/openapi.json'],
  output: {
    path: 'src/app/core/api/generated',
    header: ({ defaultValue }) => [
      ...defaultValue,
      '// @hey-api/openapi-ts v0.99.0',
      '// Regenerate: npm run build (root) runs build:specgen first, then this via the web-ui prebuild',
    ],
  },
  plugins: ['@hey-api/typescript', '@hey-api/sdk', '@hey-api/client-fetch'],
});
