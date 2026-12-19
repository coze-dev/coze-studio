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

import { useCurrentEntity } from '@flowgram-adapter/free-layout-editor';
import { type RefExpression, useNodeTestId } from '@newcoze-workflow/base';

import { MutableVariableAssign } from '@/form-extensions/components/mutable-variable-assign';
import { useField, withField } from '@/form';

import type { SetVariableItem } from '../types';

interface MutableVariableAssignFieldProps {
  right: RefExpression;
  inputParameters: SetVariableItem[];
  index: number;
}

export const MutableVariableAssignField =
  withField<MutableVariableAssignFieldProps>(
    ({ right, inputParameters, index }) => {
      const node = useCurrentEntity();
      const { name, value, onChange, readonly } = useField<RefExpression>();
      const { getNodeSetterId } = useNodeTestId();
      const testId = getNodeSetterId(name);

      return (
        <MutableVariableAssign
          value={value}
          onChange={onChange}
          readonly={readonly}
          right={right}
          inputParameters={inputParameters}
          index={index}
          node={node}
          testId={testId}
        />
      );
    },
  );
