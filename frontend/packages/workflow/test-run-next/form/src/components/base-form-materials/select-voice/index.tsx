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

import { VoiceSelect } from '@newcoze-workflow/components';

interface SelectVoiceProps {
  value?: string;
  onChange?: (v?: string) => void;
  onBlur?: () => void;
}

export const SelectVoice: React.FC<SelectVoiceProps> = ({
  onChange,
  onBlur,
  ...props
}) => {
  const handleChange = (v?: string) => {
    onChange?.(v);
    onBlur?.();
  };

  return <VoiceSelect onChange={handleChange} {...props} />;
};
