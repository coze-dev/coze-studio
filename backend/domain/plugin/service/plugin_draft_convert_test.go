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

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-studio/backend/domain/plugin/dto"
)

func TestConvertToOpenapi3DocWithServerURLAndEmptyServers(t *testing.T) {
	serverURL := "https://api.example.com"
	rawInput := `{"openapi":"3.0.1","info":{"title":"demo","description":"demo","version":"v1"},"paths":{}}`

	resp := (&pluginServiceImpl{}).ConvertToOpenapi3Doc(context.Background(), &dto.ConvertToOpenapi3DocRequest{
		RawInput:        rawInput,
		PluginServerURL: &serverURL,
	})

	require.NotNil(t, resp)
	assert.Nil(t, resp.OpenapiDoc)
	assert.Contains(t, resp.ErrMsg, "server is required and only one server is allowed")
}

func TestConvertToOpenapi3DocWithNullServer(t *testing.T) {
	serverURL := "https://api.example.com"
	rawInput := `{"openapi":"3.0.1","info":{"title":"demo","description":"demo","version":"v1"},"servers":[null],"paths":{}}`

	resp := (&pluginServiceImpl{}).ConvertToOpenapi3Doc(context.Background(), &dto.ConvertToOpenapi3DocRequest{
		RawInput:        rawInput,
		PluginServerURL: &serverURL,
	})

	require.NotNil(t, resp)
	assert.Nil(t, resp.OpenapiDoc)
	assert.Contains(t, resp.ErrMsg, "server must not be null")
}

func TestConvertToOpenapi3DocServerURLMismatch(t *testing.T) {
	serverURL := "https://other.example.com"
	rawInput := `{"openapi":"3.0.1","info":{"title":"demo","description":"demo","version":"v1"},"servers":[{"url":"https://api.example.com"}],"paths":{}}`

	resp := (&pluginServiceImpl{}).ConvertToOpenapi3Doc(context.Background(), &dto.ConvertToOpenapi3DocRequest{
		RawInput:        rawInput,
		PluginServerURL: &serverURL,
	})

	require.NotNil(t, resp)
	assert.Nil(t, resp.OpenapiDoc)
	assert.Contains(t, resp.ErrMsg, "inconsistent API URL prefix")
}

func TestConvertToOpenapi3DocServerURLMatch(t *testing.T) {
	serverURL := "https://api.example.com"
	rawInput := `{"openapi":"3.0.1","info":{"title":"demo","description":"demo","version":"v1"},"servers":[{"url":"https://api.example.com"}],"paths":{}}`

	resp := (&pluginServiceImpl{}).ConvertToOpenapi3Doc(context.Background(), &dto.ConvertToOpenapi3DocRequest{
		RawInput:        rawInput,
		PluginServerURL: &serverURL,
	})

	require.NotNil(t, resp)
	require.NotNil(t, resp.OpenapiDoc)
	assert.Empty(t, resp.ErrMsg)
}
