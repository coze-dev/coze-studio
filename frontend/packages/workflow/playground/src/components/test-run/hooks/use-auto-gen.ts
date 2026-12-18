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

import { useCallback, useEffect, useRef } from 'react';

import { StandardNodeType } from '@newcoze-workflow/base';
import { ComponentType } from '@newcoze-arch/bot-api/debugger_api';
import { debuggerApi } from '@newcoze-arch/bot-api';
import { useService } from '@flowgram-adapter/free-layout-editor';
import { type WorkflowNodeEntity } from '@flowgram-adapter/free-layout-editor';

import { generateTestsetData } from '../utils/generate-testset-data';
import { WorkflowRunService } from '../../../services';
import { useTestsetBizCtx } from './use-testset-biz-ctx';

const nodeType2ComponentType = (nodeType: StandardNodeType) => {
  switch (nodeType) {
    case StandardNodeType.SubWorkflow:
      return ComponentType.NewcozeSubWorkflow;
    case StandardNodeType.LLM:
      return ComponentType.NewcozeLLMNode;
    case StandardNodeType.Code:
      return ComponentType.NewcozeCodeNode;
    case StandardNodeType.Dataset:
      return ComponentType.NewcozeKnowledgeNode;
    case StandardNodeType.DatasetWrite:
      return ComponentType.NewcozeKnowledgeNode;
    case StandardNodeType.Api:
      return ComponentType.NewcozeToolNode;
    case StandardNodeType.Variable:
      return ComponentType.NewcozeVariableNode;
    case StandardNodeType.Start:
      return ComponentType.NewcozeStartNode;
    default:
      return ComponentType.Undefined;
  }
};

const useAutoGen = () => {
  const bizCtx = useTestsetBizCtx();
  const runService = useService<WorkflowRunService>(WorkflowRunService);

  const abortRef = useRef<AbortController | null>(null);

  const autoGen = useCallback(
    async (node: WorkflowNodeEntity) => {
      const { workflowId } = runService.globalState.config;
      abortRef.current = new AbortController();
      const { genCaseData } = await debuggerApi.AutoGenerateCaseData(
        {
          bizComponentSubject: {
            componentType: nodeType2ComponentType(
              node.flowNodeType as StandardNodeType,
            ),
            componentID: node.id,
            parentComponentID: workflowId,
            parentComponentType: ComponentType.NewcozeWorkflow,
          },
          bizCtx,
          count: 1,
        },
        { signal: abortRef.current.signal },
      );
      return generateTestsetData({ caseBase: genCaseData?.[0] });
    },
    [bizCtx],
  );

  const abort = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    runService.testFormState.autoGenerating = false;
  }, []);

  useEffect(
    () => () => {
      abort();
    },
    [],
  );

  return {
    autoGen,
    abort,
  };
};

export { useAutoGen };
