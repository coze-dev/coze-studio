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
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/coze-dev/coze-studio/backend/infra/storage"
)

func TestLocalFSStorageLifecycle(t *testing.T) {
	root := t.TempDir()
	s, err := New(context.Background(), root, "test-secret", "")
	if err != nil {
		t.Fatalf("new localfs: %v", err)
	}
	ctx := context.Background()

	key := "dir/sub/测试 file.txt"
	content := []byte("hello localfs")
	if err := s.PutObject(ctx, key, content); err != nil {
		t.Fatalf("put object: %v", err)
	}
	got, err := s.GetObject(ctx, key)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("get object: got=%q err=%v", got, err)
	}

	// PutObjectWithReader / overwrite
	if err := s.PutObjectWithReader(ctx, key, strings.NewReader("updated content")); err != nil {
		t.Fatalf("put object with reader: %v", err)
	}
	got, err = s.GetObject(ctx, key)
	if err != nil || string(got) != "updated content" {
		t.Fatalf("get updated object: got=%q err=%v", got, err)
	}

	head, err := s.HeadObject(ctx, key, storage.WithURL(true))
	if err != nil || head.Size != int64(len("updated content")) || head.URL == "" {
		t.Fatalf("head object: %+v err=%v", head, err)
	}

	// missing object
	if _, err := s.GetObject(ctx, "no/such/file"); err != storage.ErrObjectNotFound {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}

	// traversal / invalid keys are rejected
	for _, bad := range []string{"", "../escape.txt", "a/../../escape.txt", "a\\b", "/", "a//b"} {
		if err := s.PutObject(ctx, bad, []byte("x")); err == nil {
			t.Fatalf("expected invalid key %q to be rejected", bad)
		}
	}

	// signed URL
	u, err := s.GetObjectUrl(ctx, key, storage.WithExpire(60))
	if err != nil {
		t.Fatalf("get object url: %v", err)
	}
	if !strings.HasPrefix(u, "/api/static/") || !strings.Contains(u, "sign=") || !strings.Contains(u, "expires=") {
		t.Fatalf("unexpected signed url: %s", u)
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatalf("parse signed url: %v", err)
	}
	exp := parsed.Query().Get("expires")
	sign := parsed.Query().Get("sign")
	if !VerifySignedKey([]byte("test-secret"), key, exp, sign, time.Now()) {
		t.Fatalf("signed url failed verification: %s", u)
	}
	if VerifySignedKey([]byte("wrong-secret"), key, exp, sign, time.Now()) {
		t.Fatalf("wrong secret must not verify")
	}
	if VerifySignedKey([]byte("test-secret"), key, exp, sign, time.Unix(time.Now().Unix()+3600, 0)) {
		t.Fatalf("expired url must not verify")
	}
	if VerifySignedKey([]byte("test-secret"), key+"x", exp, sign, time.Now()) {
		t.Fatalf("tampered key must not verify")
	}

	// extra objects for listing
	for _, k := range []string{"list/a.txt", "list/b.txt", "list/sub/c.txt", "other.txt"} {
		if err := s.PutObject(ctx, k, []byte(k)); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
	}
	all, err := s.ListAllObjects(ctx, "list/", storage.WithURL(true))
	if err != nil || len(all) != 3 {
		t.Fatalf("list all: len=%d err=%v", len(all), err)
	}
	for _, fi := range all {
		if fi.URL == "" || !strings.HasPrefix(fi.Key, "list/") {
			t.Fatalf("unexpected listed file info: %+v", fi)
		}
	}

	page1, err := s.ListObjectsPaginated(ctx, &storage.ListObjectsPaginatedInput{Prefix: "list/", PageSize: 2})
	if err != nil || len(page1.Files) != 2 || !page1.IsTruncated || page1.Cursor == "" {
		t.Fatalf("unexpected page1: %+v err=%v", page1, err)
	}
	page2, err := s.ListObjectsPaginated(ctx, &storage.ListObjectsPaginatedInput{Prefix: "list/", PageSize: 2, Cursor: page1.Cursor})
	if err != nil || len(page2.Files) != 1 || page2.IsTruncated {
		t.Fatalf("unexpected page2: %+v err=%v", page2, err)
	}

	if err := s.DeleteObject(ctx, key); err != nil {
		t.Fatalf("delete object: %v", err)
	}
	if _, err := s.GetObject(ctx, key); err != storage.ErrObjectNotFound {
		t.Fatalf("deleted object should be missing, got %v", err)
	}
	// deleting a missing object is idempotent
	if err := s.DeleteObject(ctx, key); err != nil {
		t.Fatalf("delete missing object should be nil, got %v", err)
	}
}

func TestLocalFSSignedURLHTTP(t *testing.T) {
	root := t.TempDir()
	s, err := New(context.Background(), root, "http-secret", "")
	if err != nil {
		t.Fatalf("new localfs: %v", err)
	}
	ctx := context.Background()
	key := "images/logo.png"
	content := []byte("png-bytes")
	if err := s.PutObject(ctx, key, content); err != nil {
		t.Fatalf("put: %v", err)
	}

	h := server.Default()
	h.GET("/api/static/*filepath", ServeSignedFile)
	h.HEAD("/api/static/*filepath", ServeSignedFile)

	signed, err := s.GetObjectUrl(ctx, key, storage.WithExpire(120))
	if err != nil {
		t.Fatalf("signed url: %v", err)
	}

	w := ut.PerformRequest(h.Engine, "GET", signed, nil)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) {
		t.Fatalf("signed request failed: code=%d body=%q", w.Code, w.Body.String())
	}

	// tampered signature
	w = ut.PerformRequest(h.Engine, "GET", signed+"x", nil)
	if w.Code != 403 {
		t.Fatalf("expected 403 for bad signature, got %d", w.Code)
	}
	// missing signature
	w = ut.PerformRequest(h.Engine, "GET", "/api/static/"+key, nil)
	if w.Code != 403 {
		t.Fatalf("expected 403 for missing signature, got %d", w.Code)
	}
	// expired signature
	parsed, _ := url.Parse(signed)
	q := parsed.Query()
	expired := time.Now().Add(-time.Hour).Unix()
	q.Set("expires", strconv.FormatInt(expired, 10))
	q.Set("sign", signKey([]byte("http-secret"), key, q.Get("expires")))
	parsed.RawQuery = q.Encode()
	w = ut.PerformRequest(h.Engine, "GET", parsed.String(), nil)
	if w.Code != 403 {
		t.Fatalf("expected 403 for expired url, got %d", w.Code)
	}
	// missing object with valid signature -> 404
	missing, _ := s.GetObjectUrl(ctx, "no/such.png", storage.WithExpire(60))
	w = ut.PerformRequest(h.Engine, "GET", missing, nil)
	if w.Code != 404 {
		t.Fatalf("expected 404 for missing object, got %d", w.Code)
	}

	// files on disk must be inside root
	entries, err := os.ReadDir(filepath.Join(root, "images"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected stored file under root: %v", err)
	}
}
