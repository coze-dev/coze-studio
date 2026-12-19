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

import { MockSetDetail } from '@newcoze-agent-ide/bot-plugin/page';

const Plugin = ({
  pluginID,
  spaceID,
  toolID: propsToolID,
  mocksetID: propsMocksetID,
}: {
  pluginID: string;
  spaceID: string;
  toolID: string;
  mocksetID: string;
}) => (
  <MockSetDetail
    toolID={propsToolID}
    mocksetID={propsMocksetID}
    pluginID={pluginID}
    spaceID={spaceID}
  />
);

export default Plugin;
