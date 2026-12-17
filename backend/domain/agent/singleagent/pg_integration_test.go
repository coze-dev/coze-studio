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

package singleagent_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/domain/agent/singleagent/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/agent/singleagent/internal/dal/query"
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

func TestSingleAgentCRUDWithPostgres(t *testing.T) {
	db := openPG(t)
	ctx := context.Background()
	q := query.Use(db)
	agentID := time.Now().UnixNano() + 5000000

	d := &model.SingleAgentDraft{
		AgentID:     agentID,
		CreatorID:   1,
		SpaceID:     2,
		Name:        "pg-it-agent",
		Description: "desc",
		IconURI:     "default_icon/default_agent_icon.png",
		BotMode:     0,
	}
	if err := q.SingleAgentDraft.WithContext(ctx).Create(d); err != nil {
		t.Fatalf("create agent draft: %v", err)
	}
	defer db.Exec("DELETE FROM single_agent_draft WHERE agent_id = ?", agentID)
	if d.ID == 0 {
		t.Fatal("expected identity-generated id for single_agent_draft")
	}

	got, err := q.SingleAgentDraft.WithContext(ctx).Where(q.SingleAgentDraft.ID.Eq(d.ID)).First()
	if err != nil || got.Name != "pg-it-agent" || got.SpaceID != 2 {
		t.Fatalf("query agent draft: %v %+v", err, got)
	}

	v := &model.SingleAgentVersion{
		ID:          agentID + 1,
		AgentID:     agentID,
		CreatorID:   1,
		SpaceID:     2,
		Name:        "pg-it-agent-v1",
		Description: "desc",
		IconURI:     "",
		Version:     "v1",
		ConnectorID: 0,
		BotMode:     0,
	}
	if err := q.SingleAgentVersion.WithContext(ctx).Create(v); err != nil {
		t.Fatalf("create agent version: %v", err)
	}
	defer db.Exec("DELETE FROM single_agent_version WHERE id = ?", v.ID)
	gotV, err := q.SingleAgentVersion.WithContext(ctx).Where(q.SingleAgentVersion.ID.Eq(v.ID)).First()
	if err != nil || gotV.Name != "pg-it-agent-v1" {
		t.Fatalf("query agent version: %v %+v", err, gotV)
	}
}
