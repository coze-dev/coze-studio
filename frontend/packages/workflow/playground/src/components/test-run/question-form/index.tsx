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

import { QuestionForm as QuestionFormCore } from '@newcoze-workflow/test-run';
import { EventType } from '@newcoze-arch/bot-api/workflow_api';

import { useExecStateEntity, useGlobalState } from '@/hooks';

export const QuestionForm = () => {
  const { workflowId, spaceId } = useGlobalState();
  const exeState = useExecStateEntity();

  const nodeQuestionEvent = exeState.getNodeEvent(EventType.Question);

  return (
    <QuestionFormCore
      spaceId={spaceId}
      workflowId={workflowId}
      executeId={exeState.config.executeId}
      questionEvent={nodeQuestionEvent}
    />
  );
};
