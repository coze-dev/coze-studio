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

import { type PluginRegistryEntry } from '@newcoze-common/chat-area';

import { type PluginBizContext } from './types/biz-context';
import { BizPlugin } from './plugin';

export const getDebugCommonPluginRegistry = (props: PluginBizContext) => {
  // eslint-disable-next-line @typescript-eslint/naming-convention -- Plugin names start with uppercase as expected
  const BizPluginRegistry: PluginRegistryEntry<PluginBizContext> = {
    /**
     * Context of components throughout the plug-in lifecycle
     */
    createPluginBizContext() {
      return {
        ...props,
      };
    },
    /**
     * plug-in ontology
     */
    Plugin: BizPlugin,
  };

  return BizPluginRegistry;
};
