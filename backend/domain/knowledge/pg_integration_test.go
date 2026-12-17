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

package knowledge_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/coze-dev/coze-studio/backend/domain/knowledge/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/knowledge/internal/dal/query"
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

func TestKnowledgeCRUDWithPostgres(t *testing.T) {
	db := openPG(t)
	ctx := context.Background()
	q := query.Use(db)
	baseID := time.Now().UnixNano() + 3000000

	k := &model.Knowledge{
		ID:         baseID,
		Name:       "pg-it-knowledge",
		CreatorID:  1,
		SpaceID:    2,
		CreatedAt:  time.Now().UnixMilli(),
		UpdatedAt:  time.Now().UnixMilli(),
		Status:     1,
		FormatType: 0,
	}
	if err := q.Knowledge.WithContext(ctx).Create(k); err != nil {
		t.Fatalf("create knowledge: %v", err)
	}
	defer db.Exec("DELETE FROM knowledge WHERE id = ?", k.ID)

	got, err := q.Knowledge.WithContext(ctx).Where(q.Knowledge.ID.Eq(baseID)).First()
	if err != nil || got.Name != "pg-it-knowledge" || got.Status != 1 {
		t.Fatalf("query knowledge: %v %+v", err, got)
	}

	// Upsert path used by DAO: clause.OnConflict{UpdateAll: true}
	up := *k
	up.Name = "pg-it-knowledge-updated"
	if err := q.Knowledge.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&up); err != nil {
		t.Fatalf("upsert knowledge: %v", err)
	}
	got, err = q.Knowledge.WithContext(ctx).Where(q.Knowledge.ID.Eq(baseID)).First()
	if err != nil || got.Name != "pg-it-knowledge-updated" {
		t.Fatalf("query upserted knowledge: %v %+v", err, got)
	}

	doc := &model.KnowledgeDocument{
		ID:            baseID + 1,
		KnowledgeID:   baseID,
		Name:          "pg-it-doc",
		FileExtension: "txt",
		DocumentType:  0,
		URI:           "tos://bucket/key",
		CreatorID:     1,
		SpaceID:       2,
		CreatedAt:     time.Now().UnixMilli(),
		UpdatedAt:     time.Now().UnixMilli(),
	}
	if err := q.KnowledgeDocument.WithContext(ctx).Create(doc); err != nil {
		t.Fatalf("create document: %v", err)
	}
	defer db.Exec("DELETE FROM knowledge_document WHERE id = ?", doc.ID)

	gotDoc, err := q.KnowledgeDocument.WithContext(ctx).Where(q.KnowledgeDocument.ID.Eq(doc.ID)).First()
	if err != nil || gotDoc.Name != "pg-it-doc" {
		t.Fatalf("query document: %v %+v", err, gotDoc)
	}

	// raw SUM(CHAR_LENGTH) used by knowledge_document.go
	var totalSize int64
	if err := db.Raw("SELECT SUM(CHAR_LENGTH(content)) FROM knowledge_document_slice WHERE document_id = ? AND deleted_at IS NULL", doc.ID).Scan(&totalSize).Error; err != nil {
		t.Logf("empty sum scan err: %v", err)
	}
	if err := db.Exec("INSERT INTO knowledge_document_slice (id, knowledge_id, document_id, content, sequence, created_at, updated_at, creator_id, space_id, status) VALUES (?, ?, ?, ?, 1, 0, 0, 1, 2, 0)",
		baseID+2, baseID, doc.ID, "hello世界").Error; err != nil {
		t.Fatalf("insert slice: %v", err)
	}
	defer db.Exec("DELETE FROM knowledge_document_slice WHERE id = ?", baseID+2)
	if err := db.Raw("SELECT SUM(CHAR_LENGTH(content)) FROM knowledge_document_slice WHERE document_id = ? AND deleted_at IS NULL", doc.ID).Scan(&totalSize).Error; err != nil {
		t.Fatalf("sum scan: %v", err)
	}
	if totalSize != 7 {
		t.Fatalf("expected total size 7, got %d", totalSize)
	}
}
