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

import { useNavigate } from 'react-router-dom';
import { Helmet } from 'react-helmet';
import { type ReactNode, useEffect, useRef } from 'react';

import { useShallow } from 'zustand/react/shallow';
import { cloneDeep } from 'lodash-es';
import cx from 'classnames';
import { useUpdateAgent } from '@newcoze/entity-adapter';
import { usePageRuntimeStore } from '@newcoze/bot-detail-store/page-runtime';
import { useDiffTaskStore } from '@newcoze/bot-detail-store/diff-task';
import { useBotInfoStore } from '@newcoze/bot-detail-store/bot-info';
import { useBotDetailIsReadonly } from '@newcoze/bot-detail-store';
import { BackButton } from '@newcoze-foundation/layout';
import { type SenderInfo, useBotInfo } from '@newcoze-common/chat-area';
import { I18n } from '@newcoze-arch/i18n';
import { renderHtmlTitle } from '@newcoze-arch/bot-utils';
import { BotPageFromEnum } from '@newcoze-arch/bot-typings/common';
import { useSpaceStore } from '@newcoze-arch/bot-studio-store';
import { type DraftBot } from '@newcoze-arch/bot-api/developer_api';
import {
  ModeSelect,
  type ModeSelectProps,
} from '@newcoze-agent-ide/space-bot/component';

import { BotInfoCard } from './bot-info-card';

import s from './index.module.less';

export interface BotHeaderProps {
  pageName?: string;
  isEditLocked?: boolean;
  addonAfter?: ReactNode;
  modeOptionList: ModeSelectProps['optionList'];
  deployButton: ReactNode;
}

export const BotHeader: React.FC<BotHeaderProps> = props => {
  const navigate = useNavigate();
  const spaceID = useSpaceStore(state => state.space.id);
  const isReadonly = useBotDetailIsReadonly();
  const { pageFrom } = usePageRuntimeStore(
    useShallow(state => ({
      pageFrom: state.pageFrom,
    })),
  );

  const botInfo = useBotInfoStore();

  const { updateBotInfo } = useBotInfo();

  const botInfoRef = useRef<DraftBot>();

  useEffect(() => {
    botInfoRef.current = botInfo as DraftBot;
  }, [botInfo]);

  const { modal: updateBotModal, startEdit: editBotInfoFn } = useUpdateAgent({
    botInfoRef,
    onSuccess: (
      botID?: string,
      spaceId?: string,
      extra?: {
        botName?: string;
        botAvatar?: string;
      },
    ) => {
      updateBotInfo(oldBotInfo => {
        const botInfoMap = cloneDeep(oldBotInfo);

        if (!botID) {
          return botInfoMap;
        }
        botInfoMap[botID] = {
          url: extra?.botAvatar ?? '',
          nickname: extra?.botName ?? '',
          id: botID,
          allowMention: false,
        } satisfies SenderInfo;

        return botInfoMap;
      });
    },
  });

  const diffTask = useDiffTaskStore(state => state.diffTask);

  const goBackToBotList = () => {
    navigate(`/space/${spaceID}/develop`);
  };

  return (
    <>
      <div className={cx(s.header, 'coz-bg-primary')}>
        {/* page title */}
        <Helmet>
          <title>
            {renderHtmlTitle(
              pageFrom === BotPageFromEnum.Bot
                ? I18n.t('tab_bot_detail', {
                    bot_name: botInfo?.name ?? '',
                  })
                : I18n.t('tab_explore_bot_detail', {
                    bot_name: botInfo?.name ?? '',
                  }),
            )}
          </title>
        </Helmet>
        {/** 1. Left bot information area */}
        <div className="flex items-center">
          <BackButton onClickBack={goBackToBotList} />
          <BotInfoCard
            isReadonly={isReadonly}
            editBotInfoFn={editBotInfoFn}
            deployButton={props.deployButton}
          />
          {/** 模式选择器 */}
          {diffTask ? null : <ModeSelect optionList={props.modeOptionList} />}
        </div>

        {/* 2. Middle bot menu area - offline */}

        {/* 3. Right bot state area */}
        {props.addonAfter}
        {updateBotModal}
      </div>
    </>
  );
};
