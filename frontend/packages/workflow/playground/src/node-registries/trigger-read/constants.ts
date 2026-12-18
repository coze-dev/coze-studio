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

import { nanoid } from 'nanoid';
import { ViewVariableType } from '@newcoze-workflow/variable';

// Imported parameter path, practice running and other functions rely on this path to extract parameters
export const INPUT_PATH = 'inputs.inputParameters';

// Define fixed exported parameters
export const OUTPUTS = [
  {
    key: nanoid(),
    name: 'outputList',
    type: ViewVariableType.ArrayObject,
    children: [
      {
        key: nanoid(),
        name: 'triggerId',
        type: ViewVariableType.String,
      },
      {
        key: nanoid(),
        name: 'triggerName',
        type: ViewVariableType.String,
      },
      {
        key: nanoid(),
        name: 'createTime',
        type: ViewVariableType.String,
      },
      {
        key: nanoid(),
        name: 'triggerTime',
        type: ViewVariableType.String,
      },
      {
        key: nanoid(),
        name: 'userId',
        type: ViewVariableType.String,
      },
    ],
  },
];
