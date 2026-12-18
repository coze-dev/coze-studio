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

import { useIDENavigate } from '@newcoze-project-ide/framework';

import { type BizResourceTypeEnum } from '@/resource-folder-newcoze/type';

export const useOpenResource = () => {
  const navigate = useIDENavigate();
  return ({
    resourceId,
    resourceType,
  }: {
    resourceType?: BizResourceTypeEnum;
    resourceId?: string;
  }) => navigate(`/${resourceType}/${resourceId}`);
};
