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
  type UploadConfig,
  type FooterControlsProps,
} from '@newcoze-data/knowledge-resource-processor-core';
import { I18n } from '@newcoze-arch/i18n';

import { useTextDisplaySegmentStepCheck } from '@/hooks/common';
import { UploadFooter } from '@/components';

import {
  createTextCustomAddUpdateStore,
  type UploadTextCustomAddUpdateStore,
} from './store';
import { TextUpload, TextSegment, TextProcessing } from './steps';
import { TextCustomAddUpdateStep } from './constants';

export const TextCustomAddUpdateConfig: UploadConfig<
  TextCustomAddUpdateStep,
  UploadTextCustomAddUpdateStore
> = {
  steps: [
    {
      content: props => (
        <TextUpload
          useStore={props.useStore}
          footer={(controls: FooterControlsProps) => (
            <UploadFooter controls={controls} />
          )}
          checkStatus={undefined}
        />
      ),
      title: I18n.t('knowledge_upload_text_custom_add_title'),
      step: TextCustomAddUpdateStep.UPLOAD_CONTENT,
    },
    {
      content: props => (
        <TextSegment
          useStore={props.useStore}
          footer={(controls: FooterControlsProps) => (
            <UploadFooter controls={controls} />
          )}
          checkStatus={undefined}
        />
      ),
      title: I18n.t('kl_write_107'),
      step: TextCustomAddUpdateStep.SEGMENT_CLEANER,
    },
    {
      content: props => (
        <TextProcessing
          useStore={props.useStore}
          footer={(controls: FooterControlsProps) => (
            <UploadFooter controls={controls} />
          )}
          checkStatus={undefined}
        />
      ),
      title: I18n.t('datasets_createFileModel_step4'),
      step: TextCustomAddUpdateStep.EMBED_PROGRESS,
    },
  ],
  createStore: createTextCustomAddUpdateStore,
  useUploadMount: store => useTextDisplaySegmentStepCheck(),
};
