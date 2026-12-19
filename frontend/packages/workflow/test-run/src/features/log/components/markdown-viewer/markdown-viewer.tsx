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

import cls from 'classnames';
import { MdBoxLazy } from '@newcoze-arch/bot-md-box-adapter/lazy';

import css from './markdown-viewer.module.less';

interface MarkdownViewerProps {
  value: string;
  className?: string;
}

export const MarkdownBoxViewer: React.FC<MarkdownViewerProps> = ({
  value,
  className,
}) => (
  <div className={cls(css['md-box-viewer'], className)}>
    <MdBoxLazy markDown={value} />
  </div>
);
