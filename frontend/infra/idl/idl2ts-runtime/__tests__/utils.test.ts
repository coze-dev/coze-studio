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

import { describe, expect, it } from 'vitest';

import { unifyUrl } from '../src/utils';

describe('unifyUrl', () => {
  it('keeps the URI unchanged when there is no path parameter', () => {
    const { apiUri, unmappedParams } = unifyUrl('/api/detail', ['id'], {}, {});
    expect(apiUri).toBe('/api/detail');
    expect(unmappedParams).toEqual([]);
  });

  it('substitutes a mapped path param from the request', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:space_id/detail',
      ['space_id'],
      {},
      { space_id: '123' },
    );
    expect(apiUri).toBe('/api/123/detail');
    expect(unmappedParams).toEqual([]);
  });

  it('keeps 0 as a valid mapped path param', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:id/detail',
      ['id'],
      {},
      { id: 0 },
    );
    expect(apiUri).toBe('/api/0/detail');
    expect(unmappedParams).toEqual([]);
  });

  it('leaves the segment empty instead of "undefined" for a missing mapped param', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:id/detail',
      ['id'],
      {},
      {},
    );
    expect(apiUri).toBe('/api//detail');
    expect(unmappedParams).toEqual([]);
  });

  it('does not interpret dollar patterns in a mapped param value', () => {
    const { apiUri } = unifyUrl(
      '/api/:id/detail',
      ['id'],
      {},
      { id: 'a$$b$&c' },
    );
    expect(apiUri).toBe('/api/a$$b$&c/detail');
  });

  it('falls back to option path params for a mapped param', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:id/detail',
      ['id'],
      { pathParams: { id: 'opt' } },
      {},
    );
    expect(apiUri).toBe('/api/opt/detail');
    expect(unmappedParams).toEqual([]);
  });

  it('fills an unmapped param from option path params and reports it', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:tenant/detail',
      [],
      { pathParams: { tenant: 't1' } },
      {},
    );
    expect(apiUri).toBe('/api/t1/detail');
    expect(unmappedParams).toEqual(['tenant']);
  });

  it('keeps 0 for an unmapped option path param', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:tenant/detail',
      [],
      { pathParams: { tenant: 0 } },
      {},
    );
    expect(apiUri).toBe('/api/0/detail');
    expect(unmappedParams).toEqual(['tenant']);
  });

  it('falls back to getParams without interpreting dollar patterns', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:tenant/detail',
      [],
      { getParams: key => (key === 'tenant' ? 'p$&q' : '') },
      {},
    );
    expect(apiUri).toBe('/api/p$&q/detail');
    expect(unmappedParams).toEqual(['tenant']);
  });

  it('leaves an unmapped param empty when no value is available', () => {
    const { apiUri, unmappedParams } = unifyUrl(
      '/api/:tenant/detail',
      [],
      {},
      {},
    );
    expect(apiUri).toBe('/api//detail');
    expect(unmappedParams).toEqual(['tenant']);
  });
});
