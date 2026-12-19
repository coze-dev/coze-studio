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

import React, { useEffect } from 'react';

import {
  UnitType,
  type UnitItem,
  type ContentProps,
} from '@newcoze-data/knowledge-resource-processor-core';
import { KnowledgeE2e } from '@newcoze-data/e2e';
import { I18n } from '@newcoze-arch/i18n';
import { TableDataType } from '@newcoze-arch/bot-api/knowledge';

import { tableSettingsToString } from '@/utils';
import type {
  UploadTableState,
  UploadTableAction,
} from '@/features/knowledge-type/table/interface';
import {
  useAcceptFiles,
  useFetchTableSchemaInfo,
} from '@/features/knowledge-type/table/hooks';
import { DEFAULT_TABLE_SETTINGS_FROM_ONE, TableStatus } from '@/constants';
import { UploadUnitTable, UploadUnitFile } from '@/components';

import { useRetry, useUploadFetchTableParams } from '../services';
import { TableLocalStep } from '../../../constants';
import { getNextBtnStatus } from './utils';

export const TableUpload = <
  T extends UploadTableState<number> & UploadTableAction<number>,
>(
  props: ContentProps<T>,
) => {
  const { useStore, footer } = props;
  /** common store */
  const unitList = useStore(state => state.unitList);
  /** common action */
  const setUnitList = useStore(state => state.setUnitList);
  const setCurrentStep = useStore(state => state.setCurrentStep);
  /** table store */
  const tableSettings = useStore(state => state.tableSettings);
  /** table action */
  const setOriginTableData = useStore(state => state.setOriginTableData);
  const setTableData = useStore(state => state.setTableData);
  const setTableSettings = useStore(state => state.setTableSettings);
  const setStatus = useStore(state => state.setStatus);

  /** event action */
  const onRetry = useRetry(useStore);
  const params = useUploadFetchTableParams(useStore);
  const fetchTableInfo = useFetchTableSchemaInfo<T>(useStore);

  useEffect(() => {
    // When deleting an uploaded file, delete the table source data synchronously
    if (!unitList.length) {
      setOriginTableData({});
      setTableData({});
      setTableSettings(DEFAULT_TABLE_SETTINGS_FROM_ONE);
    }
  }, [unitList.length]);

  const accept = useAcceptFiles();

  return (
    <>
      {
        <UploadUnitFile
          setUnitList={setUnitList}
          unitList={unitList}
          onFinish={(list: UnitItem[]) => {
            setUnitList(list);
          }}
          limit={1}
          accept={accept}
          dragMainText={I18n.t('datasets_createFileModel_step2_UploadDoc')}
          dragSubText={I18n.t('datasets_unit_update_exception_tips3')}
          action={''}
          style={
            !unitList.length
              ? {}
              : {
                  display: 'none',
                }
          }
          showIllustration={false}
        />
      }
      <div className="upload-unit-table">
        <UploadUnitTable
          edit={false}
          type={UnitType.TABLE_DOC}
          unitList={unitList}
          onChange={(list: UnitItem[]) => {
            setUnitList(list);
          }}
          onRetry={onRetry}
        />
      </div>

      {footer
        ? footer([
            {
              e2e: KnowledgeE2e.UploadUnitNextBtn,
              type: 'hgltplus',
              theme: 'solid',
              text: I18n.t('datasets_createFileModel_NextBtn'),
              onClick: () => {
                setCurrentStep(TableLocalStep.CONFIGURATION);
                setStatus(TableStatus.LOADING);
                fetchTableInfo({
                  source_file: params,
                  table_data_type: TableDataType.AllData,
                  table_sheet: tableSettingsToString(tableSettings),
                });
              },
              status: getNextBtnStatus(unitList),
            },
          ])
        : null}
    </>
  );
};
