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

import { useEffect, useState, useMemo } from 'react';

import { useMemoizedFn } from 'ahooks';
import { I18n } from '@newcoze-arch/i18n';
import { CreateEnv } from '@newcoze-arch/bot-api/workflow_api';
import { intelligenceApi } from '@newcoze-arch/bot-api';
import {
  useProjectId,
  useListenMessageEvent,
  CONVERSATION_URI,
  type MessageEvent,
} from '@newcoze-project-ide/framework';

import {
  DEFAULT_CONNECTOR,
  DEBUG_CONNECTOR_ID,
  NEWCOZE_CONNECTOR_ID,
  NEWCOZE_CONNECTOR_IDS,
  ALLOW_CONNECTORS,
} from '../constants';

interface Connector {
  connectorId: string;
  connectorName?: string;
}

export const useConnectorList = () => {
  const projectId = useProjectId();

  const [connectorList, setConnectorList] = useState<Connector[]>([
    DEFAULT_CONNECTOR,
  ]);
  const [activeKey, setActiveKey] = useState(DEBUG_CONNECTOR_ID);

  const createEnv = useMemo(() => {
    if (activeKey === DEBUG_CONNECTOR_ID) {
      return CreateEnv.Draft;
    }
    return CreateEnv.Release;
  }, [activeKey]);

  const fetch = async () => {
    const res = await intelligenceApi.GetProjectPublishedConnector({
      project_id: projectId,
    });
    const data = res.data || [];
    let noNewcoze = true;
    const next = data
      .reduce((prev, current) => {
        if (!current.id) {
          return prev;
        }
        if (NEWCOZE_CONNECTOR_IDS.includes(current.id)) {
          if (noNewcoze) {
            prev.push({
              connectorId: NEWCOZE_CONNECTOR_ID,
              connectorName: I18n.t('platform_name'),
            });
            noNewcoze = false;
          }
        } else {
          prev.push({
            connectorId: current.id,
            connectorName: current.name,
          });
        }
        return prev;
      }, [] as Connector[])
      .filter(i => ALLOW_CONNECTORS.includes(i.connectorId));
    setConnectorList([DEFAULT_CONNECTOR, ...next]);
  };

  const handleTabChange = (v: string) => {
    setActiveKey(v);
  };

  const listener = useMemoizedFn((e: MessageEvent) => {
    if (e.name === 'tab' && e.data?.value === 'testrun') {
      setActiveKey(DEBUG_CONNECTOR_ID);
    }
  });

  useListenMessageEvent(CONVERSATION_URI, listener);

  useEffect(() => {
    fetch();
  }, []);

  return {
    connectorList,
    activeKey,
    createEnv,
    onTabChange: handleTabChange,
  };
};
