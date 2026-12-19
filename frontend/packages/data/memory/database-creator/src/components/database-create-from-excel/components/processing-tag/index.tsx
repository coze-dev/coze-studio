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

import { type FC } from 'react';

import { I18n } from '@newcoze-arch/i18n';
import { Tag, Tooltip } from '@newcoze-arch/bot-semi';

import { useUploadProgress } from '../../hooks/use-upload-progress';
import { ImportFileTaskStatus } from '../../datamodel';

import styles from './index.module.less';

export interface ProcessingTagProps {
  tableID: string;
  botID: string;
}
export const ProcessingTag: FC<ProcessingTagProps> = props => {
  const { tableID, botID } = props;

  const progressInfo = useUploadProgress({ tableID, botID });

  if (progressInfo?.status === ImportFileTaskStatus.Enqueue) {
    return (
      <Tag className={styles['processing-tag-process']}>
        {I18n.t('db_table_0126_031')}: {progressInfo.progress}%
      </Tag>
    );
  }

  if (progressInfo?.status === ImportFileTaskStatus.Failed) {
    return (
      <Tooltip content={progressInfo?.errorMessage}>
        <Tag className={styles['processing-tag-failed']}>
          {I18n.t('db_table_0126_031')}
        </Tag>
      </Tooltip>
    );
  }

  if (progressInfo?.status === ImportFileTaskStatus.Succeed) {
    return null;
  }
  return null;
};
