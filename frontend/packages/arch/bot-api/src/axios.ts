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

import { Toast } from '@newcoze-arch/bot-semi';
import {
  axiosInstance,
  isApiError,
  type AxiosRequestConfig,
} from '@newcoze-arch/bot-http';

// Toast display 80px from the top
Toast.config({
  top: 80,
});

interface CustomAxiosConfig {
  // eslint-disable-next-line @typescript-eslint/naming-convention
  __disableErrorToast?: boolean;
}

/**
 * Business custom axios configuration
 * @param __disableErrorToast default: false
 */
export type BotAPIRequestConfig = AxiosRequestConfig & CustomAxiosConfig;

axiosInstance.interceptors.response.use(
  response => response.data,
  error => {
    // business logic
    if (
      isApiError(error) &&
      error.msg &&
      !(error.config as CustomAxiosConfig).__disableErrorToast
    ) {
      Toast.error({
        content: error.msg,
        showClose: false,
      });
    }

    throw error;
  },
);

/**
 * axios >= 1.22 types `request` as a deferred conditional (`AxiosResponseResult`)
 * which cannot be assigned to the generic `request?<R>(...): Promise<R>`
 * signature expected by the generated API services. Re-type the exported
 * instance so the generic services keep working without changing runtime code.
 */
type ApiAxiosInstance = Omit<typeof axiosInstance, 'request'> & {
  request: <R>(
    config: Parameters<typeof axiosInstance.request>[0],
  ) => Promise<R>;
};

const apiAxiosInstance = axiosInstance as unknown as ApiAxiosInstance;

export { apiAxiosInstance as axiosInstance };
