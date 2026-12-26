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

package httprequester

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/internal/schema"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/crypto"
)

func TestInvokeRetryResendsRequestBody(t *testing.T) {
	var attempts atomic.Int32
	secondBodyCh := make(chan string, 1)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}

		if attempts.Add(1) == 1 {
			// Consume the request body and abort the connection without a
			// response so that the client retries the request.
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Errorf("response writer does not support hijacking")
				return
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.Close()
			return
		}

		secondBodyCh <- string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"success"}`))
	}))
	defer ts.Close()

	cfg := &Config{
		URLConfig: URLConfig{Tpl: ts.URL + "/retry"},
		BodyConfig: BodyConfig{
			BodyType:        BodyTypeRawText,
			TextPlainConfig: &TextPlainConfig{Tpl: "retry payload {{v1}}"},
		},
		Method:     http.MethodPost,
		RetryTimes: 1,
		Timeout:    2 * time.Second,
		MD5FieldMapping: MD5FieldMapping{
			BodyMD5Mapping: map[string]string{
				crypto.MD5HexValue("v1"): "v1",
			},
		},
	}

	hg, err := cfg.Build(context.Background(), &schema.NodeSchema{})
	require.NoError(t, err)

	result, err := hg.(*HTTPRequester).Invoke(context.Background(), map[string]any{
		"__body_bodyData_rawText_" + crypto.MD5HexValue("v1"): "value",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(200), result["statusCode"])
	assert.Equal(t, int32(2), attempts.Load())
	assert.Equal(t, "retry payload value", <-secondBodyCh)
}
