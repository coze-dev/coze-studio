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

package idgen

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func openIDGenTestDB(t *testing.T) *gorm.DB {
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

func TestPostgresIDGenSingleAndBatch(t *testing.T) {
	db := openIDGenTestDB(t)
	ctx := context.Background()
	tag := fmt.Sprintf("tc_idgen_%d", time.Now().UnixNano())
	if err := db.Exec(`INSERT INTO sys_id_segment (biz_tag, max_id, step) VALUES (?, 1000, 50)`, tag).Error; err != nil {
		t.Fatalf("insert segment: %v", err)
	}
	defer db.Exec("DELETE FROM sys_id_segment WHERE biz_tag = ?", tag)

	gen, err := NewPostgres(db, tag)
	if err != nil {
		t.Fatalf("new postgres idgen: %v", err)
	}
	id1, err := gen.GenID(ctx)
	if err != nil {
		t.Fatalf("gen id: %v", err)
	}
	if id1 < 1000 {
		t.Fatalf("expected id > 1000, got %d", id1)
	}
	ids, err := gen.GenMultiIDs(ctx, 120) // spans multiple segments (step=50)
	if err != nil {
		t.Fatalf("gen multi ids: %v", err)
	}
	if len(ids) != 120 {
		t.Fatalf("expected 120 ids, got %d", len(ids))
	}
	prev := id1
	for _, id := range ids {
		if id <= prev {
			t.Fatalf("ids not strictly increasing: %d after %d", id, prev)
		}
		prev = id
	}
	if prev-id1 != 120 {
		t.Fatalf("expected contiguous ids across segments, diff=%d", prev-id1)
	}
}

func TestPostgresIDGenConcurrentInstances(t *testing.T) {
	db := openIDGenTestDB(t)
	ctx := context.Background()
	tag := fmt.Sprintf("tc_idgen_conc_%d", time.Now().UnixNano())
	if err := db.Exec(`INSERT INTO sys_id_segment (biz_tag, max_id, step) VALUES (?, 5000, 20)`, tag).Error; err != nil {
		t.Fatalf("insert segment: %v", err)
	}
	defer db.Exec("DELETE FROM sys_id_segment WHERE biz_tag = ?", tag)

	// Two generators simulate two application instances; 4 goroutines hammer them.
	g1, err := NewPostgres(db, tag)
	if err != nil {
		t.Fatalf("gen1: %v", err)
	}
	g2, err := NewPostgres(db, tag)
	if err != nil {
		t.Fatalf("gen2: %v", err)
	}

	const goroutines = 8
	const perGoroutine = 100
	var mu sync.Mutex
	all := make([]int64, 0, goroutines*perGoroutine)
	var wg sync.WaitGroup
	var firstErr error
	for i := 0; i < goroutines; i++ {
		gen := g1
		if i%2 == 1 {
			gen = g2
		}
		wg.Add(1)
		go func(g interface {
			GenID(context.Context) (int64, error)
			GenMultiIDs(context.Context, int) ([]int64, error)
		}) {
			defer wg.Done()
			for j := 0; j < perGoroutine; j++ {
				id, err := g.GenID(ctx)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				all = append(all, id)
				mu.Unlock()
			}
		}(gen)
	}
	wg.Wait()
	if firstErr != nil {
		t.Fatalf("gen error: %v", firstErr)
	}
	if len(all) != goroutines*perGoroutine {
		t.Fatalf("expected %d ids, got %d", goroutines*perGoroutine, len(all))
	}
	seen := make(map[int64]bool, len(all))
	for _, id := range all {
		if seen[id] {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = true
	}
}
