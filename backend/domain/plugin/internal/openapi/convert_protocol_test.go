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

package openapi

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCURLHeaderFlagValuesAreNotParsedAsURL(t *testing.T) {
	testCases := []struct {
		name        string
		rawCURL     string
		headerName  string
		headerValue string
	}{
		{
			name:        "referer",
			rawCURL:     `curl 'https://api.example.com/v1/items' -e 'https://referer.example.com/page'`,
			headerName:  "Referer",
			headerValue: "https://referer.example.com/page",
		},
		{
			name:        "user-agent",
			rawCURL:     `curl 'https://api.example.com/v1/items' -A 'https://agent.example.com'`,
			headerName:  "User-Agent",
			headerValue: "https://agent.example.com",
		},
		{
			name:        "cookie",
			rawCURL:     `curl 'https://api.example.com/v1/items' -b 'https://cookie.example.com'`,
			headerName:  "Cookie",
			headerValue: "https://cookie.example.com",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := parseCURL(context.Background(), tc.rawCURL)
			require.NoError(t, err)
			assert.Equal(t, "https://api.example.com/v1/items", req.RawURL)
			assert.Equal(t, tc.headerValue, req.Header.Get(tc.headerName))
		})
	}
}

func TestCurlToOpenapi3DocKeepsRequestURLWithReferer(t *testing.T) {
	doc, _, err := CurlToOpenapi3Doc(context.Background(),
		`curl 'https://api.example.com/v1/items' -e 'https://referer.example.com/page'`)
	require.NoError(t, err)
	require.Len(t, doc.Servers, 1)
	assert.Equal(t, "https://api.example.com", doc.Servers[0].URL)
	require.Contains(t, doc.Paths, "/v1/items")
}
