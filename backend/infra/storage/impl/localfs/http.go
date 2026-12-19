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

package localfs

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
)

// ServeSignedFile serves an object from the localfs root after verifying the
// HMAC signature and expiry carried by the request query
// (?expires=<unix>&sign=<hex>). It is registered on /api/static/*filepath.
func ServeSignedFile(ctx context.Context, c *app.RequestContext) {
	f := currentFS()
	if f == nil {
		c.JSON(http.StatusNotFound, map[string]any{"code": 404, "msg": "storage not configured"})
		return
	}

	raw := strings.TrimPrefix(c.Param("filepath"), "/")
	if raw == "" {
		c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "msg": "invalid object key"})
		return
	}
	key, err := url.PathUnescape(raw)
	if err != nil {
		c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "msg": "invalid object key"})
		return
	}

	expStr := c.Query("expires")
	sign := c.Query("sign")
	if !VerifySignedKey(f.secret, key, expStr, sign, time.Now()) {
		c.JSON(http.StatusForbidden, map[string]any{"code": 403, "msg": "invalid or expired signature"})
		return
	}

	full, err := f.resolve(key)
	if err != nil {
		c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "msg": "invalid object key"})
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		c.JSON(http.StatusNotFound, map[string]any{"code": 404, "msg": "object not found"})
		return
	}

	contentType := ContentTypeForKey(key)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("X-Content-Type-Options", "nosniff")
	if string(c.Method()) == http.MethodHead {
		c.Header("Content-Length", strconv.Itoa(len(data)))
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, contentType, data)
}
