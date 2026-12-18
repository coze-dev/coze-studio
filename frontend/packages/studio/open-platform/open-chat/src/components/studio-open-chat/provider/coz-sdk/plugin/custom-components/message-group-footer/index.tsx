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

import { type CustomComponent } from '@newcoze-common/chat-area';

import { useMessageGroupFooterInfo } from './use-message-group-footer-info';
export const UIKitMessageGroupFooterPlugin: CustomComponent['MessageGroupFooter'] =
  ({ messageGroup }) => {
    const { isLatest } = messageGroup;
    const { isShowFeedbackInLastGroup, newcozeApiMessageId } =
      useMessageGroupFooterInfo(messageGroup);

    if (!isLatest || !isShowFeedbackInLastGroup || !newcozeApiMessageId) {
      return null;
    }
    return <div className="ml-[24px] mr-[24px]"></div>;
  };
