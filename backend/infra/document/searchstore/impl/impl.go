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
package impl

import (
	"context"
	"fmt"

	"github.com/coze-dev/coze-studio/backend/api/model/admin/config"
	"github.com/coze-dev/coze-studio/backend/infra/document/searchstore"
	storepgvector "github.com/coze-dev/coze-studio/backend/infra/document/searchstore/impl/pgvector"
	"github.com/coze-dev/coze-studio/backend/infra/embedding/impl"
)

type Manager = searchstore.Manager

// New creates the search store managers backed by PostgreSQL:
//   - full-text store: pg_trgm (sys_knowledge_chunks.content / metadata)
//   - vector store: pgvector (sys_knowledge_chunks.embedding)
func New(ctx context.Context, conf *config.KnowledgeConfig) ([]Manager, error) {
	db, err := storepgvector.DefaultDB()
	if err != nil {
		return nil, fmt.Errorf("get postgres db failed, err=%w", err)
	}

	textMgr, err := storepgvector.NewKeywordManager(db)
	if err != nil {
		return nil, fmt.Errorf("init postgres text store failed, err=%w", err)
	}

	emb, err := impl.GetEmbedding(ctx, conf.EmbeddingConfig)
	if err != nil {
		return nil, fmt.Errorf("init pgvector embedding failed, err=%w", err)
	}
	vecMgr, err := storepgvector.NewVectorManager(db, emb)
	if err != nil {
		return nil, fmt.Errorf("init pgvector store failed, err=%w", err)
	}

	return []Manager{textMgr, vecMgr}, nil
}
