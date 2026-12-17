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

// Package localfs implements storage.Storage on top of a shared local
// directory (e.g. an NFS mount or a Kubernetes RWX volume shared by all
// coze-studio instances). It is the high-availability fallback when an
// S3/OSS-compatible object storage is not available.
//
// Object URLs are HMAC-SHA256 signed and served by a dedicated HTTP handler
// (ServeSignedFile), so no unauthenticated file path is ever exposed.
package localfs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coze-dev/coze-studio/backend/infra/storage"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
)

const (
	envRoot     = "LOCALFS_ROOT"
	envSecret   = "LOCALFS_URL_SECRET"
	envURLBase  = "LOCALFS_URL_BASE"
	DefaultRoot = "/data/coze-files"
	DefaultBase = "/api/static"
	DefaultTTL  = 24 * 60 * 60 // seconds
)

var (
	defaultMu       sync.RWMutex
	defaultInstance *localFS
)

// currentFS returns the process-wide localfs instance configured by New.
func currentFS() *localFS {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}

func setDefaultFS(f *localFS) {
	defaultMu.Lock()
	defaultInstance = f
	defaultMu.Unlock()
}

type localFS struct {
	root    string
	secret  []byte
	urlBase string
}

func New(ctx context.Context, root, secret, urlBase string) (storage.Storage, error) {
	if root == "" {
		root = os.Getenv(envRoot)
	}
	if root == "" {
		root = DefaultRoot
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("[localfs] resolve root %q failed: %w", root, err)
	}
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return nil, fmt.Errorf("[localfs] create root %q failed: %w", absRoot, err)
	}
	if secret == "" {
		secret = os.Getenv(envSecret)
	}
	if secret == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("[localfs] generate url secret failed: %w", err)
		}
		secret = hex.EncodeToString(buf)
		logs.Warnf("[localfs] %s is not configured, using a random per-process secret; "+
			"signed URLs will not work across multiple instances until a shared secret is set", envSecret)
	}
	if urlBase == "" {
		urlBase = os.Getenv(envURLBase)
	}
	if urlBase == "" {
		urlBase = DefaultBase
	}
	f := &localFS{
		root:    absRoot,
		secret:  []byte(secret),
		urlBase: strings.TrimRight(urlBase, "/"),
	}
	setDefaultFS(f)
	return f, nil
}

// resolve maps an object key to a path inside the storage root. It rejects
// keys that could escape the root (absolute paths, parent references, NUL
// bytes, backslashes on Windows).
func (f *localFS) resolve(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("[localfs] object key is empty")
	}
	if strings.ContainsRune(key, 0) || strings.Contains(key, "\\") {
		return "", fmt.Errorf("[localfs] invalid object key %q", key)
	}
	trimmed := strings.TrimLeft(key, "/")
	if trimmed == "" {
		return "", fmt.Errorf("[localfs] invalid object key %q", key)
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return "", fmt.Errorf("[localfs] invalid object key %q", key)
		}
	}
	clean := path.Clean(trimmed)
	full := filepath.Join(f.root, filepath.FromSlash(clean))
	rootPrefix := f.root + string(os.PathSeparator)
	if full != f.root && !strings.HasPrefix(full, rootPrefix) {
		return "", fmt.Errorf("[localfs] object key %q escapes storage root", key)
	}
	return full, nil
}

func (f *localFS) PutObject(ctx context.Context, objectKey string, content []byte, opts ...storage.PutOptFn) error {
	return f.PutObjectWithReader(ctx, objectKey, bytes.NewReader(content), opts...)
}

func (f *localFS) PutObjectWithReader(ctx context.Context, objectKey string, content io.Reader, opts ...storage.PutOptFn) error {
	full, err := f.resolve(objectKey)
	if err != nil {
		return err
	}
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("[localfs] create dir failed: %w", err)
	}
	// Write to a temp file in the same directory and atomically rename it into
	// place. On a shared volume (NFS) this guarantees that concurrent readers
	// on other instances never observe a partially written object.
	tmp, err := os.CreateTemp(dir, ".localfs-tmp-*")
	if err != nil {
		return fmt.Errorf("[localfs] create temp file failed: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := io.Copy(tmp, content); err != nil {
		cleanup()
		return fmt.Errorf("[localfs] write object failed: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("[localfs] sync object failed: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("[localfs] close object failed: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("[localfs] chmod object failed: %w", err)
	}
	if err := os.Rename(tmpName, full); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("[localfs] commit object failed: %w", err)
	}
	return nil
}

func (f *localFS) GetObject(ctx context.Context, objectKey string) ([]byte, error) {
	full, err := f.resolve(objectKey)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, storage.ErrObjectNotFound
		}
		return nil, err
	}
	return data, nil
}

func (f *localFS) DeleteObject(ctx context.Context, objectKey string) error {
	full, err := f.resolve(objectKey)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (f *localFS) GetObjectUrl(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (string, error) {
	if _, err := f.resolve(objectKey); err != nil {
		return "", err
	}
	opt := storage.GetOption{}
	for _, fn := range opts {
		if fn != nil {
			fn(&opt)
		}
	}
	expire := opt.Expire
	if expire <= 0 {
		expire = DefaultTTL
	}
	return f.signedURL(objectKey, time.Now().Add(time.Duration(expire)*time.Second).Unix()), nil
}

func (f *localFS) signedURL(key string, expiresUnix int64) string {
	expStr := strconv.FormatInt(expiresUnix, 10)
	q := url.Values{}
	q.Set("expires", expStr)
	q.Set("sign", signKey(f.secret, key, expStr))
	return f.urlBase + "/" + escapeKey(key) + "?" + q.Encode()
}

func signKey(secret []byte, key, expStr string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(key))
	mac.Write([]byte("\n"))
	mac.Write([]byte(expStr))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignedKey checks the signature and expiry of a signed localfs URL.
func VerifySignedKey(secret []byte, key, expStr, sign string, now time.Time) bool {
	if key == "" || expStr == "" || sign == "" || len(secret) == 0 {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return false
	}
	if now.Unix() > exp {
		return false
	}
	expected := signKey(secret, key, expStr)
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(sign)))
}

func escapeKey(key string) string {
	parts := strings.Split(strings.TrimLeft(key, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func (f *localFS) statFileInfo(key, full string) (*storage.FileInfo, error) {
	st, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, storage.ErrObjectNotFound
		}
		return nil, err
	}
	if st.IsDir() {
		return nil, storage.ErrObjectNotFound
	}
	return &storage.FileInfo{
		Key:          key,
		LastModified: st.ModTime(),
		ETag:         fmt.Sprintf("%x-%x", st.ModTime().UnixNano(), st.Size()),
		Size:         st.Size(),
	}, nil
}

func (f *localFS) HeadObject(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (*storage.FileInfo, error) {
	full, err := f.resolve(objectKey)
	if err != nil {
		return nil, err
	}
	info, err := f.statFileInfo(objectKey, full)
	if err != nil {
		return nil, err
	}
	opt := storage.GetOption{}
	for _, fn := range opts {
		if fn != nil {
			fn(&opt)
		}
	}
	if opt.WithURL {
		info.URL, err = f.GetObjectUrl(ctx, objectKey, opts...)
		if err != nil {
			return nil, err
		}
	}
	return info, nil
}

func (f *localFS) ListAllObjects(ctx context.Context, prefix string, opts ...storage.GetOptFn) ([]*storage.FileInfo, error) {
	return f.listObjects(ctx, prefix, "", 0, opts...)
}

func (f *localFS) ListObjectsPaginated(ctx context.Context, input *storage.ListObjectsPaginatedInput, opts ...storage.GetOptFn) (*storage.ListObjectsPaginatedOutput, error) {
	if input == nil {
		return nil, fmt.Errorf("input cannot be nil")
	}
	if input.PageSize <= 0 {
		return nil, fmt.Errorf("page size must be positive")
	}
	files, err := f.listObjects(ctx, input.Prefix, input.Cursor, input.PageSize+1, opts...)
	if err != nil {
		return nil, err
	}
	out := &storage.ListObjectsPaginatedOutput{}
	if len(files) > input.PageSize {
		out.IsTruncated = true
		files = files[:input.PageSize]
	}
	out.Files = files
	if len(files) > 0 {
		out.Cursor = files[len(files)-1].Key
	}
	return out, nil
}

// listObjects lists objects whose key starts with prefix and is strictly
// greater than afterKey (empty means no lower bound). When limit > 0 at most
// limit entries are returned.
func (f *localFS) listObjects(ctx context.Context, prefix, afterKey string, limit int, opts ...storage.GetOptFn) ([]*storage.FileInfo, error) {
	keys := make([]string, 0, 64)
	err := filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(f.root, p)
		if relErr != nil {
			return nil
		}
		key := filepath.ToSlash(rel)
		if !strings.HasPrefix(key, prefix) {
			return nil
		}
		if afterKey != "" && key <= afterKey {
			return nil
		}
		keys = append(keys, key)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(keys)
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	opt := storage.GetOption{}
	for _, fn := range opts {
		if fn != nil {
			fn(&opt)
		}
	}
	out := make([]*storage.FileInfo, 0, len(keys))
	for _, key := range keys {
		full, err := f.resolve(key)
		if err != nil {
			continue
		}
		info, err := f.statFileInfo(key, full)
		if err != nil {
			if errors.Is(err, storage.ErrObjectNotFound) {
				continue
			}
			return nil, err
		}
		if opt.WithURL {
			info.URL, err = f.GetObjectUrl(ctx, key, opts...)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// ContentTypeForKey returns the mime type inferred from the object key.
func ContentTypeForKey(key string) string {
	return mime.TypeByExtension(path.Ext(key))
}
