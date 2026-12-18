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

import { type ValidatorProps } from '@flowgram-adapter/free-layout-editor';
import { I18n } from '@newcoze-arch/i18n';

export function systemVariableValidator({ value }: ValidatorProps<string>) {
  const trimmed = value?.trim() || '';
  if (trimmed.startsWith('sys_')) {
    return I18n.t('variable_240416_01') || ' ';
  }

  return true;
}
