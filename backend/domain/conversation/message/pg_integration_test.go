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

package message_test

import (
	"context"
	"os"
	"testing"

	"github.com/coze-dev/coze-studio/backend/domain/conversation/message/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/conversation/message/internal/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func TestMessageCRUDWithPostgres(t *testing.T) {
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	ctx := context.Background()
	q := query.Use(db)

	m := &model.Message{
		RunID:          1,
		ConversationID: 2,
		UserID:         "user-1",
		AgentID:        3,
		Role:           "user",
		ContentType:    "text",
		Content:        "hello pg",
		MessageType:    "text",
		Status:         1,
	}
	if err := q.Message.WithContext(ctx).Create(m); err != nil {
		t.Fatalf("create message: %v", err)
	}
	defer db.Exec("DELETE FROM message WHERE id = ?", m.ID)
	if m.ID == 0 {
		t.Fatal("expected identity id")
	}
	got, err := q.Message.WithContext(ctx).Where(q.Message.ID.Eq(m.ID)).First()
	if err != nil || got.Content != "hello pg" || got.Role != "user" {
		t.Fatalf("query message: %v %+v", err, got)
	}
}
