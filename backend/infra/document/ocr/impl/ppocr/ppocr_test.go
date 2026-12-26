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

package ppocr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestOCR(t *testing.T, handler http.HandlerFunc) (*ppocrImpl, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return &ppocrImpl{config: &Config{
		Client: server.Client(),
		URL:    server.URL,
	}}, server
}

func TestMakeRequestSuccess(t *testing.T) {
	ocr, _ := newTestOCR(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"ocrResults":[{"prunedResult":{"rec_texts":["hello","world"]}}]}}`))
	})

	texts, err := ocr.FromBase64(context.Background(), "dGVzdA==")
	require.NoError(t, err)
	assert.Equal(t, []string{"hello", "world"}, texts)
}

func TestMakeRequestReturnsErrorOnNonOKStatus(t *testing.T) {
	ocr, _ := newTestOCR(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"internal error"}`))
	})

	texts, err := ocr.FromBase64(context.Background(), "dGVzdA==")
	assert.Error(t, err)
	assert.Nil(t, texts)
}

func TestMakeRequestReturnsErrorOnMalformedResponse(t *testing.T) {
	ocr, _ := newTestOCR(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{}}`))
	})

	texts, err := ocr.FromBase64(context.Background(), "dGVzdA==")
	assert.Error(t, err)
	assert.Nil(t, texts)
}
