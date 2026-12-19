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

import { useMemoizedFn } from 'ahooks';
import { type ProductEntityType } from '@newcoze-arch/bot-api/product_api';
import { ProductApi } from '@newcoze-arch/bot-api';
import { newcozeMitt } from '@newcoze-common/newcoze-mitt';

import { type FavoriteCommParams } from '../type';
export const useFavoriteStatusRequest = ({
  productId,
  entityType,
  entityId,
  topicId,
  onChange,
  setIsFavorite,
}: FavoriteCommParams & {
  setIsFavorite: (isFavorite: boolean) => void;
}) => {
  const changeFavoriteStatus = useMemoizedFn(
    async (isCurFavorite: boolean, action: string) => {
      setIsFavorite(!isCurFavorite);
      try {
        await ProductApi.PublicFavoriteProduct({
          // Backend cannot handle empty strings
          product_id: productId || undefined,
          entity_type: entityType as ProductEntityType,
          is_cancel: isCurFavorite,
          entity_id: entityId,
          topic_id: topicId,
        });
        onChange?.(isCurFavorite ? -1 : 1);
        newcozeMitt.emit('refreshFavList', {
          id: entityId,
          numDelta: action === 'add' ? 1 : -1,
          emitPosition: 'favorite-icon-btn',
        });
      } catch (_err) {
        setIsFavorite(isCurFavorite);
      }
    },
  );
  return { changeFavoriteStatus };
};
