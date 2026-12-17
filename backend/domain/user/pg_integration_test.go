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

package user_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/domain/user/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/user/internal/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	"github.com/coze-dev/coze-studio/backend/pkg/dbutil"
	"github.com/coze-dev/coze-studio/backend/pkg/kvstore"
)

func openTestPG(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	return db
}

func TestUserSpaceCRUDWithPostgres(t *testing.T) {
	db := openTestPG(t)
	ctx := context.Background()
	q := query.Use(db)

	email := "pg-it-" + time.Now().Format("20060102150405.000000000") + "@example.com"
	u := &model.User{
		ID:         time.Now().UnixNano()/1000 + 1000000,
		Name:       "pg-it-user",
		UniqueName: "pg_it_" + time.Now().Format("150405.000000000"),
		Email:      email,
		Password:   "hashed",
	}
	if err := q.User.WithContext(ctx).Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	defer db.Exec("DELETE FROM \"user\" WHERE id = ?", u.ID)

	got, err := q.User.WithContext(ctx).Where(q.User.ID.Eq(u.ID)).First()
	if err != nil {
		t.Fatalf("query user: %v", err)
	}
	if got.Email != email || got.UserVerified {
		t.Fatalf("unexpected user: %+v", got)
	}

	// unique violation must be detected for both PG (23505) and GORM translated error
	dup := &model.User{
		ID:         u.ID + 1,
		Name:       "dup",
		UniqueName: "pg_it_dup_" + time.Now().Format("150405.000000000"),
		Email:      email,
	}
	err = q.User.WithContext(ctx).Create(dup)
	if err == nil {
		db.Exec("DELETE FROM \"user\" WHERE id = ?", dup.ID)
		t.Fatal("expected duplicate key error")
	}
	if !dbutil.IsDuplicateKeyError(err) {
		t.Fatalf("duplicate key not recognized: %v", err)
	}

	// soft delete writes gorm.DeletedAt (time.Time) into TIMESTAMPTZ column
	if _, err := q.User.WithContext(ctx).Where(q.User.ID.Eq(u.ID)).Delete(); err != nil {
		t.Fatalf("soft delete user: %v", err)
	}
	if _, err := q.User.WithContext(ctx).Where(q.User.ID.Eq(u.ID)).First(); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected not found after soft delete, got %v", err)
	}
	raw, err := q.User.WithContext(ctx).Unscoped().Where(q.User.ID.Eq(u.ID)).First()
	if err != nil {
		t.Fatalf("unscoped query: %v", err)
	}
	if !raw.DeletedAt.Valid {
		t.Fatal("expected deleted_at to be valid")
	}

	// space CRUD
	s := &model.Space{
		ID:          time.Now().UnixNano()/1000 + 2000000,
		OwnerID:     u.ID,
		Name:        "pg-it-space",
		Description: "desc",
		CreatorID:   u.ID,
	}
	if err := q.Space.WithContext(ctx).Create(s); err != nil {
		t.Fatalf("create space: %v", err)
	}
	defer db.Exec("DELETE FROM space WHERE id = ?", s.ID)
	gotSpace, err := q.Space.WithContext(ctx).Where(q.Space.ID.Eq(s.ID)).First()
	if err != nil || gotSpace.Name != "pg-it-space" {
		t.Fatalf("query space: %v %+v", err, gotSpace)
	}

	// transaction rollback
	txEmail := "pg-it-tx-" + time.Now().Format("150405.000000000") + "@example.com"
	txUser := &model.User{ID: u.ID + 999, Name: "tx", UniqueName: "tx_" + time.Now().Format("150405.000000000"), Email: txEmail}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := query.Use(tx).User.WithContext(ctx).Create(txUser); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if err == nil {
		t.Fatal("expected rollback error")
	}
	var cnt int64
	if err := db.Raw("SELECT COUNT(*) FROM \"user\" WHERE id = ?", txUser.ID).Scan(&cnt).Error; err != nil {
		t.Fatalf("count tx user: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("transaction was not rolled back, count=%d", cnt)
	}
}

func TestKVStoreAndAdvisoryLockWithPostgres(t *testing.T) {
	db := openTestPG(t)
	ctx := context.Background()

	kv := kvstore.New[map[string]string](db)
	key := "pg-it-kv-" + time.Now().Format("150405.000000000")
	if err := kv.Save(ctx, "it", key, &map[string]string{"a": "1"}); err != nil {
		t.Fatalf("kv save: %v", err)
	}
	defer kv.Delete(ctx, "it", key)
	if err := kv.Save(ctx, "it", key, &map[string]string{"a": "2"}); err != nil {
		t.Fatalf("kv upsert: %v", err)
	}
	got, err := kv.Get(ctx, "it", key)
	if err != nil || (*got)["a"] != "2" {
		t.Fatalf("kv get: %v %+v", err, got)
	}
	if err := kv.Delete(ctx, "it", key); err != nil {
		t.Fatalf("kv delete: %v", err)
	}
	if _, err := kv.Get(ctx, "it", key); !errors.Is(err, kvstore.ErrKeyNotFound) {
		t.Fatalf("expected ErrKeyNotFound, got %v", err)
	}

	// two concurrent critical sections must not overlap
	var mu sync.Mutex
	inCritical := 0
	maxConcurrent := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := postgres.WithAdvisoryLock(ctx, db, "coze_it_lock", func() error {
				mu.Lock()
				inCritical++
				if inCritical > maxConcurrent {
					maxConcurrent = inCritical
				}
				mu.Unlock()
				time.Sleep(150 * time.Millisecond)
				mu.Lock()
				inCritical--
				mu.Unlock()
				return nil
			}); err != nil {
				t.Errorf("advisory lock: %v", err)
			}
		}()
	}
	wg.Wait()
	if maxConcurrent != 1 {
		t.Fatalf("advisory lock allowed %d concurrent critical sections", maxConcurrent)
	}
}
