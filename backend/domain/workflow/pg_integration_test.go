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

package workflow_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/internal/repo/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/internal/repo/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func openPG(t *testing.T) *gorm.DB {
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

func TestWorkflowCRUDWithPostgres(t *testing.T) {
	db := openPG(t)
	ctx := context.Background()
	q := query.Use(db)
	id := time.Now().UnixNano() + 7000000

	meta := &model.WorkflowMeta{
		ID:          id,
		Name:        "pg-it-workflow",
		Description: "desc",
		IconURI:     "",
		Status:      0,
		ContentType: 0,
		Mode:        0,
		CreatorID:   1,
		AuthorID:    1,
		SpaceID:     2,
	}
	if err := q.WorkflowMeta.WithContext(ctx).Create(meta); err != nil {
		t.Fatalf("create workflow meta: %v", err)
	}
	defer db.Exec("DELETE FROM workflow_meta WHERE id = ?", id)

	draft := &model.WorkflowDraft{
		ID:             id,
		Canvas:         "{}",
		InputParams:    "[]",
		OutputParams:   "[]",
		TestRunSuccess: false,
		Modified:       false,
		CommitID:       "1",
	}
	if err := q.WorkflowDraft.WithContext(ctx).Create(draft); err != nil {
		t.Fatalf("create workflow draft: %v", err)
	}
	defer db.Exec("DELETE FROM workflow_draft WHERE id = ?", id)

	got, err := q.WorkflowMeta.WithContext(ctx).Where(q.WorkflowMeta.ID.Eq(id)).First()
	if err != nil || got.Name != "pg-it-workflow" {
		t.Fatalf("query workflow meta: %v %+v", err, got)
	}
	gotDraft, err := q.WorkflowDraft.WithContext(ctx).Where(q.WorkflowDraft.ID.Eq(id)).First()
	if err != nil || gotDraft.Canvas != "{}" || gotDraft.CommitID != "1" {
		t.Fatalf("query workflow draft: %v %+v", err, gotDraft)
	}

	// transaction across draft+meta
	err = db.Transaction(func(tx *gorm.DB) error {
		tq := query.Use(tx)
		if _, err := tq.WorkflowDraft.WithContext(ctx).Where(tq.WorkflowDraft.ID.Eq(id)).Updates(map[string]any{"canvas": "{\"nodes\":[]}"}); err != nil {
			return err
		}
		_, err := tq.WorkflowMeta.WithContext(ctx).Where(tq.WorkflowMeta.ID.Eq(id)).UpdateSimple(tq.WorkflowMeta.Status.Value(1))
		return err
	})
	if err != nil {
		t.Fatalf("transaction update: %v", err)
	}
	gotDraft, _ = q.WorkflowDraft.WithContext(ctx).Where(q.WorkflowDraft.ID.Eq(id)).First()
	if gotDraft.Canvas != "{\"nodes\":[]}" {
		t.Fatalf("unexpected canvas: %s", gotDraft.Canvas)
	}

	// delete meta (soft delete)
	if _, err := q.WorkflowMeta.WithContext(ctx).Where(q.WorkflowMeta.ID.Eq(id)).Delete(); err != nil {
		t.Fatalf("delete workflow meta: %v", err)
	}
	if _, err := q.WorkflowMeta.WithContext(ctx).Where(q.WorkflowMeta.ID.Eq(id)).First(); err == nil {
		t.Fatal("expected workflow meta soft deleted")
	}
}
