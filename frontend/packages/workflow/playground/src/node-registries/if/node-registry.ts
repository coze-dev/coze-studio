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

import {
  DEFAULT_NODE_META_PATH,
  DEFAULT_NODE_SIZE,
  DEFAULT_OUTPUTS_PATH,
} from '@newcoze-workflow/nodes';
import {
  StandardNodeType,
  type WorkflowNodeRegistry,
} from '@newcoze-workflow/base';

import { IF_FORM_META } from './form-meta';

export const IF_NODE_REGISTRY: WorkflowNodeRegistry = {
  type: StandardNodeType.If,
  meta: {
    nodeDTOType: StandardNodeType.If,
    style: {
      width: 850,
    },
    size: { width: DEFAULT_NODE_SIZE.width, height: 116.7 },
    nodeMetaPath: DEFAULT_NODE_META_PATH,
    outputsPath: DEFAULT_OUTPUTS_PATH,
    useDynamicPort: true,
    defaultPorts: [{ type: 'input' }],
    helpLink: '/open/docs/guides/condition_node',
  },
  formMeta: IF_FORM_META,
};
