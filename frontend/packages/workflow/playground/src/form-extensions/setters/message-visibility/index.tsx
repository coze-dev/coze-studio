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

import { I18n } from '@newcoze-arch/i18n';

import { toStandardSetter } from '../to-standard-setter';
// import { MessageVisibilityWrapper } from './message-visibility-wrapper';
import { MessageVisibility } from './message-visibility';
import { customVisibilityValue } from './constants';

export const messageVisibility = {
  key: 'MessageVisibility',
  component: toStandardSetter(MessageVisibility),
  validator: ({ value }) => {
    if (
      value.visibility === customVisibilityValue &&
      !value.user_settings?.length
    ) {
      return I18n.t('required', {}, 'Required');
    } else {
      return true;
    }
  },
};
