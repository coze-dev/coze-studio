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

import { type ReactNode, forwardRef } from 'react';

import Icon, { type IconProps } from '@douyinfe/semi-icons';

export type IconFactoryProps = Omit<IconProps, 'svg' | 'ref'>;

export const IconFactory = (svg: ReactNode) =>
  forwardRef<HTMLSpanElement, IconFactoryProps>((props, ref) => (
    <Icon svg={svg} {...props} ref={ref} />
  ));
