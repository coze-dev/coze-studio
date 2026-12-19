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

import { ceil } from 'lodash-es';

export const simpleformatNumber = (num: number | string) =>
  new Intl.NumberFormat('en-US').format(parseInt(String(num)));

export const formatBytes = (bytes: number, decimals = 2) => {
  if (!bytes) {
    return '0 Byte';
  }

  const k = 1024;
  const dm = decimals < 0 ? 0 : decimals;
  const sizes = ['Bytes', 'KB', 'MB', 'GB', 'TB', 'PB', 'EB', 'ZB', 'YB'];

  const i = Math.floor(Math.log(bytes) / Math.log(k));

  const digit = parseFloat((bytes / Math.pow(k, i)).toFixed(dm));

  return `${digit} ${sizes[i]}`;
};
const THOUSAND = 1e3;
const MILLION = 1e6;
const BILLION = 1e9;
const TRILLION = 1e12;
//Convert numbers into K, M, and other units
export const formatNumber = (num: number) => {
  const absNum = Math.abs(num);
  if (absNum >= TRILLION) {
    return `${ceil(num / TRILLION, 1)}T`;
  }
  if (absNum >= BILLION) {
    return `${ceil(num / BILLION, 1)}B`;
  }
  if (absNum >= MILLION) {
    return `${ceil(num / MILLION, 1)}M`;
  }
  if (absNum >= THOUSAND) {
    return `${ceil(num / THOUSAND, 1)}K`;
  }
  return num;
};

// Convert a number to a percentage, round it up
export const formatPercent = (num?: number): string => {
  if (num === undefined || num === null) {
    return 'NaN%';
  }
  const percentage = num * 100;

  let formatted = percentage.toFixed(1);

  // If the decimal place is 0, remove the decimal point and 0.
  if (formatted.endsWith('.0')) {
    formatted = formatted.slice(0, -2);
  }

  // Add a percent sign and return the result
  return `${formatted}%`;
};

// Format time, milliseconds, one decimal place reserved
// For example, 6.7s, 3.2min, 100ms, 1.3h
// The unit is chosen from the rounded value so that values just below a
// boundary are promoted (59999ms -> 1min, 3599999ms -> 1h, 9999.6ms -> 10s).
const formatTimeUnit = (value: number, unit: string) => {
  const fixed = value.toFixed(1);
  return fixed.endsWith('.0')
    ? `${fixed.slice(0, -2)}${unit}`
    : `${fixed}${unit}`;
};

export const formatTime = (ms: number) => {
  const absMs = Math.abs(ms);

  if (Math.abs(Number((ms / 60000).toFixed(1))) >= 60) {
    return formatTimeUnit(ms / 3600000, 'h');
  }

  if (Math.abs(Number((ms / 1000).toFixed(1))) >= 60) {
    return formatTimeUnit(ms / 60000, 'min');
  }

  if (absMs >= 10000 || Math.abs(Number(ms.toFixed(0))) >= 10000) {
    return formatTimeUnit(ms / 1000, 's');
  }

  return `${ms.toFixed(0)}ms`;
};

export const getEllipsisCount = (num: number, max: number): string =>
  num > max ? `${max}+` : `${num}`;

/**
 * @Deprecated doesn't know what this function does...
 */
export const exhaustiveCheck = (_v: never) => {
  // empty
};

export async function sleep(timer = 3000) {
  return new Promise<void>(resolve => {
    setTimeout(() => resolve(), timer);
  });
}
