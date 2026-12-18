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

import { getFlags } from '@newcoze-arch/bot-flags';
/**
 * Verify whether it can be encapsulated
 * Can @returns be encapsulated?
 */
export function checkEncapsulateGray() {
  const FLAGS = getFlags();
  return !!FLAGS['bot.automation.encapsulate'];
}
