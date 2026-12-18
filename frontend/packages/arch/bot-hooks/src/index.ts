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

export {
  useSetResponsiveBodyStyle,
  useIsResponsive,
} from '@newcoze-arch/bot-hooks-adapter';
export {
  useRouteConfig,
  TRouteConfigGlobal,
  useIsResponsiveByRouteConfig,
  useLoggedIn,
  useLineClamp,
  useInitialValue,
  useExposure,
  UseExposureParams,
  useComponentState,
  ComponentStateUpdateFunc,
  useDragAndPasteUpload,
  UseDragAndPasteUploadParam,
  useDefaultExPandCheck,
  useResetLocationState,
  PlacementEnum,
  useLayoutContext,
  LayoutContext,
  usePageState,
  PageStateUpdateFunc,
  useUserSenderInfo,
  useMessageReportEvent,
} from '@newcoze-arch/bot-hooks-base';

export {
  usePageJumpService,
  usePageJumpResponse,
  SceneResponseType,
} from './page-jump';
export {
  SceneType,
  PageType,
  WorkflowModalState,
  OpenModeType,
} from './page-jump/config';
