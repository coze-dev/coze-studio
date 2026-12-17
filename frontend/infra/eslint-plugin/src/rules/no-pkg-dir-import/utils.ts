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

import path from 'path';

export function exportPathMatch(importPath: string, pkgExportPath: string) {
  if (importPath === pkgExportPath) {
    return true;
  }
  const pkgExportBasename = path.posix.basename(pkgExportPath);

  if (importPath.startsWith(path.posix.dirname(pkgExportPath))) {
    if (pkgExportBasename === '*') {
      return true;
    }
    if (path.posix.dirname(importPath) === path.posix.dirname(pkgExportPath)) {
      return pkgExportBasename === `*${path.posix.extname(importPath)}`;
    }
  }
  return false;
}
