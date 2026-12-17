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

package pgvector

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/retriever"

	"github.com/coze-dev/coze-studio/backend/infra/document/searchstore"
	embeddinghttp "github.com/coze-dev/coze-studio/backend/infra/embedding/impl/http"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func TestLiveE2EGBGEVectorRetrieve(t *testing.T) {
	if os.Getenv("LIVE_E2E") == "" {
		t.Skip("set LIVE_E2E=1 to run")
	}
	db, err := ormpostgres.New()
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	SetDefaultDB(db)
	ctx := context.Background()
	addr := os.Getenv("LIVE_EMBEDDING_ADDR")
	if addr == "" {
		addr = "http://127.0.0.1:18000"
	}
	emb, err := embeddinghttp.NewEmbedding(addr, 512, 100)
	if err != nil {
		t.Fatalf("http embedder: %v", err)
	}
	collection := "opencoze_1000007"

	cases := []struct {
		name string
		mode string
		st   searchstore.SearchStoreType
		q    string
		want string
	}{
		{"vector", ModeVector, searchstore.TypeVectorStore, "小猫喜欢吃什么食物", "鱼肉"},
		{"keyword", ModeKeyword, searchstore.TypeTextStore, "向量检索", "向量"},
		{"hybrid", ModeHybrid, searchstore.TypeVectorStore, "北京的气候", "北京"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mgr, err := NewManager(&ManagerConfig{DB: db, Embedding: emb, StoreType: tc.st, Mode: tc.mode, Dim: 512})
			if err != nil {
				t.Fatalf("new manager: %v", err)
			}
			ss, err := mgr.GetSearchStore(ctx, collection)
			if err != nil {
				t.Fatalf("get store: %v", err)
			}
			docs, err := ss.Retrieve(ctx, tc.q, retriever.WithTopK(3))
			if err != nil {
				t.Fatalf("retrieve: %v", err)
			}
			fmt.Printf("[%s] query=%q hits=%d\n", tc.name, tc.q, len(docs))
			for i, d := range docs {
				fmt.Printf("  #%d id=%s score=%v content=%q\n", i+1, d.ID, d.Score(), truncate(d.Content, 60))
			}
			if len(docs) == 0 {
				t.Fatalf("no hits")
			}
			found := false
			for _, d := range docs {
				if strings.Contains(strings.ToLower(d.Content), strings.ToLower(tc.want)) {
					found = true
				}
			}
			if !found {
				t.Fatalf("top hits do not contain %q", tc.want)
			}
		})
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
