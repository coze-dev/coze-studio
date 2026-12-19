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

package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	envConverterURL   = "DOC_PREVIEW_CONVERTER_URL"
	envConverterToken = "DOC_PREVIEW_CONVERTER_TOKEN"
	envTimeoutSeconds = "DOC_PREVIEW_TIMEOUT_SECONDS"
	defaultTimeoutSec = 120
)

// Supports reports whether the file extension needs to be converted to PDF
// before the browser can render it in the built-in PDF viewer.
func Supports(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "docx", "doc":
		return true
	default:
		return false
	}
}

// Enabled reports whether a document preview converter endpoint is configured.
func Enabled() bool {
	return strings.TrimSpace(os.Getenv(envConverterURL)) != ""
}

// ReviewObjectKey returns the object key used to cache the PDF preview of a review.
func ReviewObjectKey(reviewID int64) string {
	return fmt.Sprintf("DocPreview/review_%d.pdf", reviewID)
}

// DocumentObjectKey returns the object key used to cache the PDF preview of a document.
func DocumentObjectKey(documentID int64) string {
	return fmt.Sprintf("DocPreview/doc_%d.pdf", documentID)
}

func converterURL() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv(envConverterURL)), "/")
}

func timeout() time.Duration {
	sec := defaultTimeoutSec
	if v := strings.TrimSpace(os.Getenv(envTimeoutSeconds)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			sec = n
		}
	}
	return time.Duration(sec) * time.Second
}

// ConvertToPDF converts an Office document to PDF using a Gotenberg-compatible
// conversion service. The filename extension is used by LibreOffice to detect
// the input format.
func ConvertToPDF(ctx context.Context, filename string, content []byte) ([]byte, error) {
	base := converterURL()
	if base == "" {
		return nil, errors.New("document preview converter is not configured")
	}
	if len(content) == 0 {
		return nil, errors.New("empty document content")
	}
	if filename == "" {
		filename = "document.docx"
	}
	filename = filepath.Base(filename)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("files", filename)
	if err != nil {
		return nil, fmt.Errorf("create multipart form file failed: %w", err)
	}
	if _, err = part.Write(content); err != nil {
		return nil, fmt.Errorf("write multipart form file failed: %w", err)
	}
	if err = writer.Close(); err != nil {
		return nil, fmt.Errorf("close multipart writer failed: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout())
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/forms/libreoffice/convert", &body)
	if err != nil {
		return nil, fmt.Errorf("create convert request failed: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token := strings.TrimSpace(os.Getenv(envConverterToken)); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("call convert service failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil {
		return nil, fmt.Errorf("read convert response failed: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := string(data)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("convert service returned status=%d body=%s", resp.StatusCode, msg)
	}
	if len(data) < 4 || string(data[:4]) != "%PDF" {
		return nil, fmt.Errorf("convert service returned non-PDF content, bytes=%d", len(data))
	}
	return data, nil
}
