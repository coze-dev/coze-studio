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

// Package postgres implements cache.Cmdable on top of the PostgreSQL
// sys_kv_cache UNLOGGED table, replacing Redis in single-PG deployments.
package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/cache"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	"github.com/coze-dev/coze-studio/backend/pkg/envkey"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
	"github.com/coze-dev/coze-studio/backend/pkg/safego"
)

// ErrNil mirrors redis.Nil: returned when a key does not exist.
var ErrNil = errors.New("pgcache: nil")

func New(db *gorm.DB) cache.Cmdable {
	if db == nil {
		opened, err := ormpostgres.New()
		if err != nil {
			logs.Errorf("[cache-postgres] open db failed: %v", err)
			return &pgCache{}
		}
		db = opened
	}
	cache.SetDefaultNilError(ErrNil)
	c := &pgCache{db: db}
	c.startCleaner()
	return c
}

type pgCache struct {
	db *gorm.DB
}

func (c *pgCache) startCleaner() {
	if c.db == nil {
		return
	}
	interval := time.Duration(envkey.GetIntD("CACHE_CLEAN_INTERVAL_SECONDS", 300)) * time.Second
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	safego.Go(context.Background(), func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			if err := c.db.Exec("DELETE FROM sys_kv_cache WHERE expires_at IS NOT NULL AND expires_at < NOW()").Error; err != nil {
				logs.Warnf("[cache-postgres] cleanup expired keys failed: %v", err)
			}
		}
	})
}

// ---------- cmd implementations ----------

type baseCmd struct{ err error }

func (b *baseCmd) Err() error { return b.err }
func (b *baseCmd) setErr(err error) {
	if err != nil {
		b.err = err
	}
}

type stringCmd struct {
	baseCmd
	val string
}

func (c *stringCmd) Result() (string, error) { return c.val, c.err }
func (c *stringCmd) Val() string             { return c.val }
func (c *stringCmd) Int64() (int64, error) {
	if c.err != nil {
		return 0, c.err
	}
	return strconv.ParseInt(c.val, 10, 64)
}
func (c *stringCmd) Bytes() ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	return []byte(c.val), nil
}

type intCmd struct {
	baseCmd
	val int64
}

func (c *intCmd) Result() (int64, error) { return c.val, c.err }

type boolCmd struct {
	baseCmd
	val bool
}

func (c *boolCmd) Result() (bool, error) { return c.val, c.err }

type statusCmd struct {
	baseCmd
	val string
}

func (c *statusCmd) Result() (string, error) { return c.val, c.err }

type mapStringStringCmd struct {
	baseCmd
	val map[string]string
}

func (c *mapStringStringCmd) Result() (map[string]string, error) { return c.val, c.err }

type stringSliceCmd struct {
	baseCmd
	val []string
}

func (c *stringSliceCmd) Result() ([]string, error) { return c.val, c.err }

// ---------- value helpers ----------

func encodeValue(v interface{}) ([]byte, error) {
	switch val := v.(type) {
	case nil:
		return []byte{}, nil
	case []byte:
		return val, nil
	case string:
		return []byte(val), nil
	case error:
		return nil, val
	default:
		return []byte(fmt.Sprint(v)), nil
	}
}

func ttlMillis(expiration time.Duration) int64 {
	if expiration <= 0 {
		return 0
	}
	return expiration.Milliseconds()
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows) || errors.Is(err, gorm.ErrRecordNotFound)
}

// ---------- string commands ----------

func (c *pgCache) doSet(ctx context.Context, db *gorm.DB, key string, value interface{}, expiration time.Duration) (string, error) {
	if db == nil {
		return "", fmt.Errorf("pgcache: db is nil")
	}
	b, err := encodeValue(value)
	if err != nil {
		return "", err
	}
	ms := ttlMillis(expiration)
	err = db.WithContext(ctx).Exec(`
		INSERT INTO sys_kv_cache (k, v, expires_at)
		VALUES (?, ?, CASE WHEN ? > 0 THEN NOW() + (? * INTERVAL '1 millisecond') ELSE NULL END)
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v, expires_at = EXCLUDED.expires_at
	`, key, b, ms, ms).Error
	if err != nil {
		return "", err
	}
	return "OK", nil
}

func (c *pgCache) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) cache.StatusCmd {
	cmd := &statusCmd{}
	cmd.val, cmd.err = c.doSet(ctx, c.db, key, value, expiration)
	return cmd
}

// SetNX sets key only if it does not exist (or has expired). It is an extra
// helper beyond cache.Cmdable, mirroring Redis SETNX semantics.
func (c *pgCache) SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) cache.BoolCmd {
	cmd := &boolCmd{}
	b, err := encodeValue(value)
	if err != nil {
		cmd.err = err
		return cmd
	}
	ms := ttlMillis(expiration)
	res := c.db.WithContext(ctx).Exec(`
		INSERT INTO sys_kv_cache (k, v, expires_at)
		VALUES (?, ?, CASE WHEN ? > 0 THEN NOW() + (? * INTERVAL '1 millisecond') ELSE NULL END)
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v, expires_at = EXCLUDED.expires_at
		WHERE sys_kv_cache.expires_at IS NOT NULL AND sys_kv_cache.expires_at <= NOW()
	`, key, b, ms, ms)
	if res.Error != nil {
		cmd.err = res.Error
		return cmd
	}
	cmd.val = res.RowsAffected > 0
	return cmd
}

func (c *pgCache) doGet(ctx context.Context, db *gorm.DB, key string) (string, error) {
	var raw []byte
	err := db.WithContext(ctx).Raw(`
		SELECT v FROM sys_kv_cache
		WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
	`, key).Row().Scan(&raw)
	if err != nil {
		if isNoRows(err) {
			return "", ErrNil
		}
		return "", err
	}
	return string(raw), nil
}

func (c *pgCache) Get(ctx context.Context, key string) cache.StringCmd {
	cmd := &stringCmd{}
	cmd.val, cmd.err = c.doGet(ctx, c.db, key)
	return cmd
}

func (c *pgCache) doIncrBy(ctx context.Context, db *gorm.DB, key string, value int64) (int64, error) {
	var out string
	err := db.WithContext(ctx).Raw(`
		INSERT INTO sys_kv_cache (k, v)
		VALUES (?, convert_to((?::bigint)::text, 'UTF8'))
		ON CONFLICT (k) DO UPDATE SET
			v = CASE
				WHEN sys_kv_cache.expires_at IS NOT NULL AND sys_kv_cache.expires_at <= NOW()
					THEN convert_to((?::bigint)::text, 'UTF8')
				ELSE convert_to(((convert_from(sys_kv_cache.v, 'UTF8')::bigint) + (?::bigint))::text, 'UTF8')
			END,
			expires_at = CASE
				WHEN sys_kv_cache.expires_at IS NOT NULL AND sys_kv_cache.expires_at <= NOW()
					THEN NULL
				ELSE sys_kv_cache.expires_at
			END
		RETURNING convert_from(v, 'UTF8')
	`, key, value, value, value).Row().Scan(&out)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(out, 10, 64)
}

func (c *pgCache) IncrBy(ctx context.Context, key string, value int64) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doIncrBy(ctx, c.db, key, value)
	return cmd
}

func (c *pgCache) Incr(ctx context.Context, key string) cache.IntCmd {
	return c.IncrBy(ctx, key, 1)
}

// ---------- hash commands ----------

func (c *pgCache) doHSet(ctx context.Context, db *gorm.DB, key string, values ...interface{}) (int64, error) {
	if len(values)%2 != 0 {
		return 0, fmt.Errorf("pgcache: HSet requires field/value pairs")
	}
	var added int64
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var raw []byte
		var expiresAt sql.NullTime
		err := tx.Raw(`
			SELECT v, expires_at FROM sys_kv_cache
			WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
			FOR UPDATE
		`, key).Row().Scan(&raw, &expiresAt)
		existing := map[string]string{}
		exists := true
		if err != nil {
			if !isNoRows(err) {
				return err
			}
			exists = false
		} else if len(raw) > 0 {
			if err := json.Unmarshal(raw, &existing); err != nil {
				return fmt.Errorf("pgcache: corrupted hash value for key %s: %w", key, err)
			}
		}
		for i := 0; i < len(values); i += 2 {
			field := fmt.Sprint(values[i])
			val, err := encodeValue(values[i+1])
			if err != nil {
				return err
			}
			if _, ok := existing[field]; !ok {
				added++
			}
			existing[field] = string(val)
		}
		b, err := json.Marshal(existing)
		if err != nil {
			return err
		}
		if exists {
			return tx.Exec(`UPDATE sys_kv_cache SET v = ? WHERE k = ?`, b, key).Error
		}
		return tx.Exec(`INSERT INTO sys_kv_cache (k, v, expires_at) VALUES (?, ?, NULL)`, key, b).Error
	})
	return added, err
}

func (c *pgCache) HSet(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doHSet(ctx, c.db, key, values...)
	return cmd
}

func (c *pgCache) doHGetAll(ctx context.Context, db *gorm.DB, key string) (map[string]string, error) {
	var raw []byte
	err := db.WithContext(ctx).Raw(`
		SELECT v FROM sys_kv_cache
		WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
	`, key).Row().Scan(&raw)
	out := map[string]string{}
	if err != nil {
		if isNoRows(err) {
			return out, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *pgCache) HGetAll(ctx context.Context, key string) cache.MapStringStringCmd {
	cmd := &mapStringStringCmd{}
	cmd.val, cmd.err = c.doHGetAll(ctx, c.db, key)
	return cmd
}

// ---------- generic commands ----------

func (c *pgCache) doDel(ctx context.Context, db *gorm.DB, keys ...string) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	res := db.WithContext(ctx).Exec(`DELETE FROM sys_kv_cache WHERE k IN ?`, keys)
	return res.RowsAffected, res.Error
}

func (c *pgCache) Del(ctx context.Context, keys ...string) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doDel(ctx, c.db, keys...)
	return cmd
}

func (c *pgCache) doExists(ctx context.Context, db *gorm.DB, keys ...string) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	var count int64
	err := db.WithContext(ctx).Raw(`
		SELECT COUNT(*) FROM sys_kv_cache
		WHERE k IN ? AND (expires_at IS NULL OR expires_at > NOW())
	`, keys).Scan(&count).Error
	return count, err
}

func (c *pgCache) Exists(ctx context.Context, keys ...string) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doExists(ctx, c.db, keys...)
	return cmd
}

func (c *pgCache) doExpire(ctx context.Context, db *gorm.DB, key string, expiration time.Duration) (bool, error) {
	ms := ttlMillis(expiration)
	var res *gorm.DB
	if ms > 0 {
		res = db.WithContext(ctx).Exec(`
			UPDATE sys_kv_cache
			SET expires_at = NOW() + (? * INTERVAL '1 millisecond')
			WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
		`, ms, key)
	} else {
		// Non-positive TTL removes the key (Redis semantics).
		res = db.WithContext(ctx).Exec(`DELETE FROM sys_kv_cache WHERE k = ?`, key)
	}
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (c *pgCache) Expire(ctx context.Context, key string, expiration time.Duration) cache.BoolCmd {
	cmd := &boolCmd{}
	cmd.val, cmd.err = c.doExpire(ctx, c.db, key, expiration)
	return cmd
}

// ---------- list commands ----------

func (c *pgCache) withList(ctx context.Context, db *gorm.DB, key string, fn func(list []string) ([]string, bool)) ([]string, error) {
	var result []string
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var raw []byte
		var expiresAt sql.NullTime
		err := tx.Raw(`
			SELECT v, expires_at FROM sys_kv_cache
			WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
			FOR UPDATE
		`, key).Row().Scan(&raw, &expiresAt)
		exists := true
		if err != nil {
			if !isNoRows(err) {
				return err
			}
			exists = false
		}
		list := []string{}
		if exists && len(raw) > 0 {
			if err := json.Unmarshal(raw, &list); err != nil {
				return fmt.Errorf("pgcache: corrupted list value for key %s: %w", key, err)
			}
		}
		newList, write := fn(list)
		result = newList
		if !write {
			return nil
		}
		b, err := json.Marshal(newList)
		if err != nil {
			return err
		}
		if exists {
			return tx.Exec(`UPDATE sys_kv_cache SET v = ? WHERE k = ?`, b, key).Error
		}
		// Preserve expiry: newly created lists don't expire.
		return tx.Exec(`INSERT INTO sys_kv_cache (k, v, expires_at) VALUES (?, ?, NULL)`, key, b).Error
	})
	return result, err
}

func (c *pgCache) doLPush(ctx context.Context, db *gorm.DB, key string, values ...interface{}) (int64, error) {
	list, err := c.withList(ctx, db, key, func(list []string) ([]string, bool) {
		for _, v := range values {
			b, _ := encodeValue(v)
			list = append([]string{string(b)}, list...)
		}
		return list, len(values) > 0
	})
	return int64(len(list)), err
}

func (c *pgCache) LPush(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doLPush(ctx, c.db, key, values...)
	return cmd
}

func (c *pgCache) doRPush(ctx context.Context, db *gorm.DB, key string, values ...interface{}) (int64, error) {
	list, err := c.withList(ctx, db, key, func(list []string) ([]string, bool) {
		for _, v := range values {
			b, _ := encodeValue(v)
			list = append(list, string(b))
		}
		return list, len(values) > 0
	})
	return int64(len(list)), err
}

func (c *pgCache) RPush(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	cmd.val, cmd.err = c.doRPush(ctx, c.db, key, values...)
	return cmd
}

func resizeIndex(idx int64, length int) (int, bool) {
	if idx < 0 {
		idx = int64(length) + idx
	}
	if idx < 0 || idx >= int64(length) {
		return 0, false
	}
	return int(idx), true
}

func (c *pgCache) doLIndex(ctx context.Context, db *gorm.DB, key string, index int64) (string, error) {
	var out string
	found := false
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var raw []byte
		err := tx.Raw(`
			SELECT v FROM sys_kv_cache
			WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
		`, key).Row().Scan(&raw)
		if err != nil {
			if isNoRows(err) {
				return nil
			}
			return err
		}
		var list []string
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &list); err != nil {
				return err
			}
		}
		i, ok := resizeIndex(index, len(list))
		if ok {
			out = list[i]
			found = true
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNil
	}
	return out, nil
}

func (c *pgCache) LIndex(ctx context.Context, key string, index int64) cache.StringCmd {
	cmd := &stringCmd{}
	cmd.val, cmd.err = c.doLIndex(ctx, c.db, key, index)
	return cmd
}

func (c *pgCache) doLRange(ctx context.Context, db *gorm.DB, key string, start, stop int64) ([]string, error) {
	var raw []byte
	err := db.WithContext(ctx).Raw(`
		SELECT v FROM sys_kv_cache
		WHERE k = ? AND (expires_at IS NULL OR expires_at > NOW())
	`, key).Row().Scan(&raw)
	if err != nil {
		if isNoRows(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var list []string
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
	}
	n := int64(len(list))
	if n == 0 {
		return []string{}, nil
	}
	if start < 0 {
		start = n + start
	}
	if stop < 0 {
		stop = n + stop
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if start > stop || start >= n || stop < 0 {
		return []string{}, nil
	}
	out := make([]string, 0, stop-start+1)
	out = append(out, list[start:stop+1]...)
	return out, nil
}

func (c *pgCache) LRange(ctx context.Context, key string, start, stop int64) cache.StringSliceCmd {
	cmd := &stringSliceCmd{}
	cmd.val, cmd.err = c.doLRange(ctx, c.db, key, start, stop)
	return cmd
}

func (c *pgCache) doLPop(ctx context.Context, db *gorm.DB, key string) (string, error) {
	var popped string
	found := false
	_, err := c.withList(ctx, db, key, func(list []string) ([]string, bool) {
		if len(list) == 0 {
			return list, false
		}
		popped = list[0]
		found = true
		return list[1:], true
	})
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrNil
	}
	return popped, nil
}

func (c *pgCache) LPop(ctx context.Context, key string) cache.StringCmd {
	cmd := &stringCmd{}
	cmd.val, cmd.err = c.doLPop(ctx, c.db, key)
	return cmd
}

func (c *pgCache) doLSet(ctx context.Context, db *gorm.DB, key string, index int64, value interface{}) (string, error) {
	b, err := encodeValue(value)
	if err != nil {
		return "", err
	}
	var setErr error
	_, err = c.withList(ctx, db, key, func(list []string) ([]string, bool) {
		i, ok := resizeIndex(index, len(list))
		if !ok {
			setErr = fmt.Errorf("pgcache: index out of range")
			return list, false
		}
		list[i] = string(b)
		return list, true
	})
	if setErr != nil {
		return "", setErr
	}
	if err != nil {
		return "", err
	}
	return "OK", nil
}

func (c *pgCache) LSet(ctx context.Context, key string, index int64, value interface{}) cache.StatusCmd {
	cmd := &statusCmd{}
	cmd.val, cmd.err = c.doLSet(ctx, c.db, key, index, value)
	return cmd
}

// ---------- pipeline ----------

type pipelineOp func(ctx context.Context, pc *pgCache) cache.Cmder

type pgPipeline struct {
	db  *gorm.DB
	ops []pipelineOp
	mu  sync.Mutex
}

func (c *pgCache) Pipeline() cache.Pipeliner {
	return &pgPipeline{db: c.db}
}

func (p *pgPipeline) add(op pipelineOp) {
	p.mu.Lock()
	p.ops = append(p.ops, op)
	p.mu.Unlock()
}

func (p *pgPipeline) Exec(ctx context.Context) ([]cache.Cmder, error) {
	p.mu.Lock()
	ops := p.ops
	p.ops = nil
	p.mu.Unlock()

	results := make([]cache.Cmder, len(ops))
	txErr := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		pc := &pgCache{db: tx}
		for i, op := range ops {
			results[i] = op(ctx, pc)
		}
		return nil
	})
	return results, txErr
}

// The pipeline methods below enqueue operations and return command handles.
func (p *pgPipeline) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) cache.StatusCmd {
	cmd := &statusCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doSet(ctx, pc.db, key, value, expiration)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Get(ctx context.Context, key string) cache.StringCmd {
	cmd := &stringCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doGet(ctx, pc.db, key)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) IncrBy(ctx context.Context, key string, value int64) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doIncrBy(ctx, pc.db, key, value)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Incr(ctx context.Context, key string) cache.IntCmd {
	return p.IncrBy(ctx, key, 1)
}

func (p *pgPipeline) HSet(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doHSet(ctx, pc.db, key, values...)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) HGetAll(ctx context.Context, key string) cache.MapStringStringCmd {
	cmd := &mapStringStringCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doHGetAll(ctx, pc.db, key)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Del(ctx context.Context, keys ...string) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doDel(ctx, pc.db, keys...)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Exists(ctx context.Context, keys ...string) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doExists(ctx, pc.db, keys...)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Expire(ctx context.Context, key string, expiration time.Duration) cache.BoolCmd {
	cmd := &boolCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doExpire(ctx, pc.db, key, expiration)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) LIndex(ctx context.Context, key string, index int64) cache.StringCmd {
	cmd := &stringCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doLIndex(ctx, pc.db, key, index)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) LPush(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doLPush(ctx, pc.db, key, values...)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) RPush(ctx context.Context, key string, values ...interface{}) cache.IntCmd {
	cmd := &intCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doRPush(ctx, pc.db, key, values...)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) LSet(ctx context.Context, key string, index int64, value interface{}) cache.StatusCmd {
	cmd := &statusCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doLSet(ctx, pc.db, key, index, value)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) LPop(ctx context.Context, key string) cache.StringCmd {
	cmd := &stringCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doLPop(ctx, pc.db, key)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) LRange(ctx context.Context, key string, start, stop int64) cache.StringSliceCmd {
	cmd := &stringSliceCmd{}
	p.add(func(ctx context.Context, pc *pgCache) cache.Cmder {
		cmd.val, cmd.err = pc.doLRange(ctx, pc.db, key, start, stop)
		return cmd
	})
	return cmd
}

func (p *pgPipeline) Pipeline() cache.Pipeliner { return p }

var (
	_ cache.Cmdable   = (*pgCache)(nil)
	_ cache.Pipeliner = (*pgPipeline)(nil)
)
