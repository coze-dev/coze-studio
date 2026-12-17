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

package conversation_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/domain/conversation/conversation/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/conversation/conversation/internal/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func TestConversationCRUDWithPostgres(t *testing.T) {
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	ctx := context.Background()
	q := query.Use(db)

	c := &model.Conversation{
		ConnectorID: 0,
		AgentID:     123,
		Scene:       0,
		SectionID:   0,
		CreatorID:   1,
		Status:      1,
		Name:        "pg-it-conv",
		UserID:      "user-1",
	}
	if err := q.Conversation.WithContext(ctx).Create(c); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	defer db.Exec("DELETE FROM conversation WHERE id = ?", c.ID)
	if c.ID == 0 {
		t.Fatal("expected identity id")
	}
	got, err := q.Conversation.WithContext(ctx).Where(q.Conversation.ID.Eq(c.ID)).First()
	if err != nil || got.UserID != "user-1" || got.Name != "pg-it-conv" {
		t.Fatalf("query conversation: %v %+v", err, got)
	}
	// update
	if _, err := q.Conversation.WithContext(ctx).Where(q.Conversation.ID.Eq(c.ID)).UpdateSimple(q.Conversation.Name.Value("pg-it-conv-2")); err != nil {
		t.Fatalf("update conversation: %v", err)
	}
	got, _ = q.Conversation.WithContext(ctx).Where(q.Conversation.ID.Eq(c.ID)).First()
	if got.Name != "pg-it-conv-2" {
		t.Fatalf("unexpected name %s", got.Name)
	}
	_ = gorm.ErrRecordNotFound
	_ = time.Now()
}
