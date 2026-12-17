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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/cache"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func openCacheTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := ormpostgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	return db
}

func TestPostgresCacheStringAndTTL(t *testing.T) {
	db := openCacheTestDB(t)
	ctx := context.Background()
	cli := New(db)
	prefix := fmt.Sprintf("tc_cache_%d", time.Now().UnixNano())
	k := prefix + ":k1"
	defer db.Exec("DELETE FROM sys_kv_cache WHERE k LIKE ?", prefix+"%")

	if got, err := cli.Set(ctx, k, "hello", 0).Result(); err != nil || got != "OK" {
		t.Fatalf("set failed: %q %v", got, err)
	}
	if v, err := cli.Get(ctx, k).Result(); err != nil || v != "hello" {
		t.Fatalf("get failed: %q %v", v, err)
	}
	if !errors.Is(cli.Get(ctx, prefix+":missing").Err(), cache.Nil) || !errors.Is(cli.Get(ctx, prefix+":missing").Err(), ErrNil) {
		t.Fatalf("expected cache.Nil for missing key, got %v", cli.Get(ctx, prefix+":missing").Err())
	}

	// overwrite with ON CONFLICT
	if err := cli.Set(ctx, k, []byte("world"), 0).Err(); err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	if v := cli.Get(ctx, k).Val(); v != "world" {
		t.Fatalf("expected world after overwrite, got %q", v)
	}

	// TTL expiration
	ttlKey := prefix + ":ttl"
	if err := cli.Set(ctx, ttlKey, "temp", 1200*time.Millisecond).Err(); err != nil {
		t.Fatalf("set ttl failed: %v", err)
	}
	if v, err := cli.Get(ctx, ttlKey).Result(); err != nil || v != "temp" {
		t.Fatalf("ttl key should exist before expiry: %q %v", v, err)
	}
	time.Sleep(1500 * time.Millisecond)
	if err := cli.Get(ctx, ttlKey).Err(); !errors.Is(err, cache.Nil) {
		t.Fatalf("expected expired key to return cache.Nil, got %v", err)
	}

	// Exists / Del
	if n, err := cli.Exists(ctx, k, ttlKey, prefix+":none").Result(); err != nil || n != 1 {
		t.Fatalf("expected only 1 live key, got %d %v", n, err)
	}
	if n, err := cli.Del(ctx, k, k).Result(); err != nil || n != 1 {
		t.Fatalf("expected del 1, got %d %v", n, err)
	}
	if n, _ := cli.Exists(ctx, k).Result(); n != 0 {
		t.Fatalf("key should be deleted, exists=%d", n)
	}
}

func TestPostgresCacheIncrAndSetNX(t *testing.T) {
	db := openCacheTestDB(t)
	ctx := context.Background()
	cli := New(db).(*pgCache)
	prefix := fmt.Sprintf("tc_cache_incr_%d", time.Now().UnixNano())
	k := prefix + ":cnt"
	defer db.Exec("DELETE FROM sys_kv_cache WHERE k LIKE ?", prefix+"%")

	if v, err := cli.Incr(ctx, k).Result(); err != nil || v != 1 {
		t.Fatalf("incr new key: %d %v", v, err)
	}
	if v, err := cli.IncrBy(ctx, k, 5).Result(); err != nil || v != 6 {
		t.Fatalf("incrby: %d %v", v, err)
	}
	if v := cli.Get(ctx, k).Val(); v != "6" {
		t.Fatalf("expected stored value 6, got %q", v)
	}

	// Incr on an expired key starts from the delta again.
	expKey := prefix + ":exp"
	_ = cli.Set(ctx, expKey, "100", 1200*time.Millisecond).Err()
	time.Sleep(1500 * time.Millisecond)
	if v, err := cli.IncrBy(ctx, expKey, 2).Result(); err != nil || v != 2 {
		t.Fatalf("incr on expired key: %d %v", v, err)
	}

	// SetNX
	nxKey := prefix + ":nx"
	if ok, err := cli.SetNX(ctx, nxKey, "first", 0).Result(); err != nil || !ok {
		t.Fatalf("first setnx should succeed: %v %v", ok, err)
	}
	if ok, err := cli.SetNX(ctx, nxKey, "second", 0).Result(); err != nil || ok {
		t.Fatalf("second setnx should fail: %v %v", ok, err)
	}
	if v := cli.Get(ctx, nxKey).Val(); v != "first" {
		t.Fatalf("setnx overwrote existing value: %q", v)
	}
	// Expired key can be re-acquired.
	_ = cli.Set(ctx, nxKey, "old", 1200*time.Millisecond).Err()
	time.Sleep(1500 * time.Millisecond)
	if ok, err := cli.SetNX(ctx, nxKey, "new", 0).Result(); err != nil || !ok {
		t.Fatalf("setnx on expired key should succeed: %v %v", ok, err)
	}
	if v := cli.Get(ctx, nxKey).Val(); v != "new" {
		t.Fatalf("expected new value, got %q", v)
	}
}

func TestPostgresCacheHashAndExpire(t *testing.T) {
	db := openCacheTestDB(t)
	ctx := context.Background()
	cli := New(db)
	prefix := fmt.Sprintf("tc_cache_hash_%d", time.Now().UnixNano())
	k := prefix + ":h"
	defer db.Exec("DELETE FROM sys_kv_cache WHERE k LIKE ?", prefix+"%")

	if n, err := cli.HSet(ctx, k, "f1", "v1", "f2", 2).Result(); err != nil || n != 2 {
		t.Fatalf("hset new: %d %v", n, err)
	}
	if n, err := cli.HSet(ctx, k, "f1", "v1-new", "f3", "v3").Result(); err != nil || n != 1 {
		t.Fatalf("hset merge expected 1 added, got %d %v", n, err)
	}
	all, err := cli.HGetAll(ctx, k).Result()
	if err != nil {
		t.Fatalf("hgetall: %v", err)
	}
	if len(all) != 3 || all["f1"] != "v1-new" || all["f2"] != "2" || all["f3"] != "v3" {
		t.Fatalf("unexpected hash: %+v", all)
	}
	empty, err := cli.HGetAll(ctx, prefix+":missing").Result()
	if err != nil || len(empty) != 0 {
		t.Fatalf("missing hash should return empty map, got %+v %v", empty, err)
	}

	// Expire
	if ok, err := cli.Expire(ctx, k, 1200*time.Millisecond).Result(); err != nil || !ok {
		t.Fatalf("expire existing key: %v %v", ok, err)
	}
	if ok, _ := cli.Expire(ctx, prefix+":missing", time.Minute).Result(); ok {
		t.Fatalf("expire missing key should return false")
	}
	time.Sleep(1500 * time.Millisecond)
	if n, _ := cli.Exists(ctx, k).Result(); n != 0 {
		t.Fatalf("key should be expired, exists=%d", n)
	}
	if ok, _ := cli.Expire(ctx, k, time.Minute).Result(); ok {
		t.Fatalf("expire expired key should return false")
	}
}

func TestPostgresCacheListAndPipeline(t *testing.T) {
	db := openCacheTestDB(t)
	ctx := context.Background()
	cli := New(db)
	prefix := fmt.Sprintf("tc_cache_list_%d", time.Now().UnixNano())
	k := prefix + ":list"
	defer db.Exec("DELETE FROM sys_kv_cache WHERE k LIKE ?", prefix+"%")

	if n, err := cli.RPush(ctx, k, "b", "c").Result(); err != nil || n != 2 {
		t.Fatalf("rpush: %d %v", n, err)
	}
	if n, err := cli.LPush(ctx, k, "a").Result(); err != nil || n != 3 {
		t.Fatalf("lpush: %d %v", n, err)
	}
	if list, err := cli.LRange(ctx, k, 0, -1).Result(); err != nil || len(list) != 3 || list[0] != "a" || list[2] != "c" {
		t.Fatalf("lrange: %+v %v", list, err)
	}
	if v, err := cli.LIndex(ctx, k, 1).Result(); err != nil || v != "b" {
		t.Fatalf("lindex 1: %q %v", v, err)
	}
	if v, err := cli.LIndex(ctx, k, -1).Result(); err != nil || v != "c" {
		t.Fatalf("lindex -1: %q %v", v, err)
	}
	if err := cli.LIndex(ctx, k, 99).Err(); !errors.Is(err, cache.Nil) {
		t.Fatalf("lindex out of range should return cache.Nil, got %v", err)
	}
	if _, err := cli.LSet(ctx, k, -1, "cc").Result(); err != nil {
		t.Fatalf("lset: %v", err)
	}
	if v, err := cli.LPop(ctx, k).Result(); err != nil || v != "a" {
		t.Fatalf("lpop: %q %v", v, err)
	}
	if list, err := cli.LRange(ctx, k, 0, -1).Result(); err != nil || len(list) != 2 || list[1] != "cc" {
		t.Fatalf("lrange after lpop/lset: %+v %v", list, err)
	}
	// Pipeline: LPush + RPush + Expire (mirrors interrupt_event_store usage)
	lk := prefix + ":pipe"
	pipe := cli.Pipeline()
	c1 := pipe.LPush(ctx, lk, "top")
	c2 := pipe.RPush(ctx, lk, "e1", "e2")
	c3 := pipe.Expire(ctx, lk, time.Minute)
	cmders, err := pipe.Exec(ctx)
	if err != nil {
		t.Fatalf("pipeline exec: %v", err)
	}
	if len(cmders) != 3 {
		t.Fatalf("expected 3 cmders, got %d", len(cmders))
	}
	v1, _ := c1.Result()
	v2, _ := c2.Result()
	v3, _ := c3.Result()
	if v1 != 1 || v2 != 3 || !v3 {
		t.Fatalf("unexpected pipeline results: %d %d %v", v1, v2, v3)
	}
	if list, _ := cli.LRange(ctx, lk, 0, -1).Result(); len(list) != 3 || list[0] != "top" || list[2] != "e2" {
		t.Fatalf("unexpected pipelined list: %+v", list)
	}
	if err := cli.LPop(ctx, lk).Err(); err != nil {
		t.Fatalf("lpop after pipeline: %v", err)
	}
}
