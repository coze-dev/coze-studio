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
  type IEventCallbacks,
  type IMessage,
} from '@newcoze-common/chat-uikit-shared';

interface RenderNodeBaseProps extends Pick<IEventCallbacks, 'onCardSendMsg'> {
  isDisable: boolean | undefined;
  readonly: boolean | undefined;
}
export interface RenderNodeEntryProps extends RenderNodeBaseProps {
  message: IMessage;
}
export interface ChatflowNodeData {
  card_type: 'QUESTION' | 'INPUT';
  input_card_data?: {
    type: string;
    name: string;
  }[];
  question_card_data?: {
    // eslint-disable-next-line @typescript-eslint/naming-convention
    Title: string;
    // eslint-disable-next-line @typescript-eslint/naming-convention
    Options: { name: string }[];
  };
}
export interface ChatflowNodeData {
  card_type: 'QUESTION' | 'INPUT';
  input_card_data?: {
    type: string;
    name: string;
  }[];
  question_card_data?: {
    // eslint-disable-next-line @typescript-eslint/naming-convention
    Title: string;
    // eslint-disable-next-line @typescript-eslint/naming-convention
    Options: { name: string }[];
  };
}
