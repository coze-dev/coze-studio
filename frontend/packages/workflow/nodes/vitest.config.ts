/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import { resolve } from 'path';

import { defineConfig } from '@newcoze-arch/vitest-config';

export default defineConfig(
  {
    dirname: __dirname,
    preset: 'web',
    test: {
      setupFiles: ['src/__tests__/setup-vitest.ts'],
      alias: {
        '@byted-sami/speech-sdk': resolve('src/__mocks__/speeck-sdk.ts'),
      },
      coverage: {
        provider: 'v8',
        reporter: ['cobertura', 'text', 'html', 'clover', 'json'],
        exclude: ['stories'],
        include: ['src'],
      },
    },
  },
  {
    fixSemi: true,
  },
);
