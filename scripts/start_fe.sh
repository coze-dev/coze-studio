#!/usr/bin/env bash
#
# Copyright 2025 coze-dev Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#


set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FRONTEND_DIR="${1:-${SCRIPT_DIR}/../frontend}"

pushd "${FRONTEND_DIR}/apps/newcoze"
echo -e "Entering frontend build output directory: ${FRONTEND_DIR}/apps/newcoze"


# Check if dist directory exists and is not empty
if [ ! -d "dist" ] || [ -z "$(ls -A dist 2>/dev/null)" ]; then
  echo -e "dist directory does not exist or is empty, initializing environment..."
  bash ${SCRIPT_DIR}/setup_fe.sh
else
  echo "dist directory exists and is not empty, skipping environment initialization"
fi
popd

echo -e "Starting backend service..."
make web

echo -e "Starting frontend service..."
pushd "${FRONTEND_DIR}/apps/newcoze"
WEB_SERVER_PORT=8888 npm run dev
popd