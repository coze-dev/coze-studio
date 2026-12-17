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

package plugin_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	pluginModel "github.com/coze-dev/coze-studio/backend/crossdomain/plugin/model"
	"github.com/coze-dev/coze-studio/backend/domain/plugin/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/plugin/internal/dal/query"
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

func TestPluginCRUDWithPostgres(t *testing.T) {
	db := openPG(t)
	ctx := context.Background()
	q := query.Use(db)
	id := time.Now().UnixNano() + 4000000

	p := &model.Plugin{
		ID:          id,
		SpaceID:     1,
		DeveloperID: 2,
		AppID:       0,
		IconURI:     "default_icon/plugin_default_icon.png",
		ServerURL:   "http://localhost:8080/openapi.json",
		PluginType:  1,
		Version:     "v1.0.0",
		Manifest:    &pluginModel.PluginManifest{},
	}
	if err := q.Plugin.WithContext(ctx).Create(p); err != nil {
		t.Fatalf("create plugin: %v", err)
	}
	defer db.Exec("DELETE FROM plugin WHERE id = ?", id)

	got, err := q.Plugin.WithContext(ctx).Where(q.Plugin.ID.Eq(id)).First()
	if err != nil {
		t.Fatalf("query plugin: %v", err)
	}
	if got.ServerURL != p.ServerURL || got.Version != "v1.0.0" || got.Manifest == nil {
		t.Fatalf("unexpected plugin: %+v", got)
	}

	// upsert JSONB field
	p2 := *p
	p2.Version = "v2.0.0"
	if err := q.Plugin.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&p2); err != nil {
		t.Fatalf("upsert plugin: %v", err)
	}
	got, err = q.Plugin.WithContext(ctx).Where(q.Plugin.ID.Eq(id)).First()
	if err != nil || got.Version != "v2.0.0" {
		t.Fatalf("query upserted plugin: %v %+v", err, got)
	}

	pd := &model.PluginDraft{
		ID:          id + 1,
		SpaceID:     1,
		DeveloperID: 2,
		AppID:       0,
		IconURI:     "",
		ServerURL:   "http://localhost:8080/draft.json",
		PluginType:  1,
		Manifest:    &pluginModel.PluginManifest{},
	}
	if err := q.PluginDraft.WithContext(ctx).Create(pd); err != nil {
		t.Fatalf("create plugin draft: %v", err)
	}
	defer db.Exec("DELETE FROM plugin_draft WHERE id = ?", pd.ID)
	gotDraft, err := q.PluginDraft.WithContext(ctx).Where(q.PluginDraft.ID.Eq(pd.ID)).First()
	if err != nil || gotDraft.ServerURL != pd.ServerURL {
		t.Fatalf("query plugin draft: %v %+v", err, gotDraft)
	}

	// agent_tool_draft with OnConflict DoNothing
	tool := &model.AgentToolDraft{
		ID:          id + 2,
		AgentID:     id + 100,
		PluginID:    id,
		ToolID:      id + 3,
		CreatedAt:   time.Now().UnixMilli(),
		SubURL:      "/test",
		Method:      "GET",
		ToolName:    "pg_it_tool",
		ToolVersion: "v1",
	}
	if err := q.AgentToolDraft.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(tool); err != nil {
		t.Fatalf("create agent tool draft: %v", err)
	}
	defer db.Exec("DELETE FROM agent_tool_draft WHERE id = ?", tool.ID)
	// duplicate on unique (agent_id, tool_name) should be silently ignored
	dup := *tool
	dup.ID = tool.ID + 1
	if err := q.AgentToolDraft.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&dup); err != nil {
		t.Fatalf("on conflict do nothing failed: %v", err)
	}
	var cnt int64
	if err := db.Raw("SELECT COUNT(*) FROM agent_tool_draft WHERE agent_id = ?", tool.AgentID).Scan(&cnt).Error; err != nil {
		t.Fatalf("count tools: %v", err)
	}
	if cnt != 1 {
		t.Fatalf("expected 1 tool after conflict do nothing, got %d", cnt)
	}
}
