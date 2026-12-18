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

import { useRequest } from 'ahooks';
import { explore } from '@newcoze/api-schema';
import {
  PluginCard,
  type PluginCardProps,
  PluginCardSkeleton,
} from '@newcoze-community/components';
import { SearchInput, useUsageModal } from '@newcoze-community/components';
import { I18n } from '@newcoze-arch/i18n';
import { IconCozDocument } from '@coze-arch/coze-design/icons';
import { TabBar, Button } from '@coze-arch/coze-design';
import { ProductEntityType } from '@newcoze-arch/bot-api/product_api';
import useUrlState from '@ahooksjs/use-url-state';

import {
  PageList,
  PluginCateTab,
  type TaskListServiceRes,
} from '../../components/plugin-page-list';

const { TabPanel } = TabBar;

const entityTypeMap = {
  [PluginCateTab.Local]: ProductEntityType.Plugin,
  [PluginCateTab.Newcoze]: ProductEntityType.SaasPlugin,
};

export const PluginPage = () => {
  const { node: usageInvokeModal, open: openUsageInvokeModal } = useUsageModal(
    {},
  );

  const { data: enableSaaSPlugin } = useRequest(async () => {
    const res = await explore.PublicGetMarketPluginConfig({});
    return res.data?.enable_saas_plugin || false;
  });

  const [{ tab }, setState] = useUrlState<{ tab: PluginCateTab }>(
    {
      tab: PluginCateTab.Local,
    },
    {
      navigateMode: 'replace',
    },
  );

  const customFilters = (
    <div className="flex justify-between items-center mt-[12px] mx-[24px]">
      <TabBar
        tabBarClassName="mb-[20px]"
        type="button"
        activeKey={tab}
        onChange={newTab => {
          setState({ tab: newTab as PluginCateTab });
        }}
      >
        <TabPanel tab="本地插件" itemKey={PluginCateTab.Local} />
        {enableSaaSPlugin ? (
          <TabPanel tab="Newcoze插件" itemKey={PluginCateTab.Newcoze} />
        ) : null}
      </TabBar>
      {tab === PluginCateTab.Newcoze ? (
        <Button
          className="mx-[24px]"
          onClick={() => {
            openUsageInvokeModal();
          }}
        >
          用量查看
        </Button>
      ) : (
        <Button
          className="mx-[24px]"
          color="primary"
          icon={<IconCozDocument />}
          onClick={() => {
            window.open(
              'https://github.com/newcoze/newcoze/wiki/4.-%E6%8F%92%E4%BB%B6%E9%85%8D%E7%BD%AE',
              '_blank',
            );
          }}
        >
          配置 newcoze.com 插件
        </Button>
      )}
    </div>
  );

  return (
    <>
      <PageList
        title={
          <div className="flex justify-between items-center">
            <h2 className="leading-[72px] text-[20px] m-[0] pl-[24px] pr-[24px]">
              {I18n.t('Plugins')}
            </h2>
            {tab === PluginCateTab.Newcoze && (
              <>
                <SearchInput border entityType={ProductEntityType.Plugin} />
                <div className="w-[88px]" />
              </>
            )}
          </div>
        }
        type={tab}
        getDataList={getPluginData}
        customFilters={customFilters}
        renderCard={data => <PluginCard {...(data as PluginCardProps)} />}
        renderCardSkeleton={() => <PluginCardSkeleton />}
      />
      {usageInvokeModal}
    </>
  );
};

const PAGE_SIZE = 20;

// 滚动加载
const getPluginData = async (
  tab?: PluginCateTab,
  curData?: TaskListServiceRes,
): Promise<TaskListServiceRes> => {
  const reqPageNum = curData ? curData.page + 1 : 1;

  const res = await explore.PublicGetProductList({
    entity_type: entityTypeMap[tab || PluginCateTab.Local],
    sort_type: explore.product_common.SortType.Newest,
    page_num: reqPageNum,
    page_size: PAGE_SIZE,
  });
  const { products = [], has_more = false } = res.data || {};

  return {
    list: products,
    page: reqPageNum,
    has_more,
  };
};
