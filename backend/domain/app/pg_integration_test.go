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

package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/coze-dev/coze-studio/backend/domain/app/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/app/internal/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func TestAppDraftCRUDWithPostgres(t *testing.T) {
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	ctx := context.Background()
	q := query.Use(db)
	id := time.Now().UnixNano() + 6000000

	a := &model.AppDraft{
		ID:          id,
		SpaceID:     1,
		OwnerID:     2,
		IconURI:     "",
		Name:        "pg-it-app",
		Description: "desc",
	}
	if err := q.AppDraft.WithContext(ctx).Create(a); err != nil {
		t.Fatalf("create app draft: %v", err)
	}
	defer db.Exec("DELETE FROM app_draft WHERE id = ?", id)
	got, err := q.AppDraft.WithContext(ctx).Where(q.AppDraft.ID.Eq(id)).First()
	if err != nil || got.Name != "pg-it-app" {
		t.Fatalf("query app draft: %v %+v", err, got)
	}
	if _, err := q.AppDraft.WithContext(ctx).Where(q.AppDraft.ID.Eq(id)).Delete(); err != nil {
		t.Fatalf("soft delete app: %v", err)
	}
	if _, err := q.AppDraft.WithContext(ctx).Where(q.AppDraft.ID.Eq(id)).First(); err == nil {
		t.Fatal("expected app soft deleted")
	}
}
