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
	"math"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/document"
	"github.com/coze-dev/coze-studio/backend/infra/document/searchstore"
	embeddinginfra "github.com/coze-dev/coze-studio/backend/infra/embedding"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

type fakeEmbedder struct {
	dim int
}

func (f *fakeEmbedder) EmbedStrings(ctx context.Context, texts []string, opts ...embedding.Option) ([][]float64, error) {
	out := make([][]float64, len(texts))
	for i, text := range texts {
		vec := make([]float64, f.dim)
		for _, r := range text {
			bucket := int(r) % f.dim
			if bucket < 0 {
				bucket += f.dim
			}
			vec[bucket] += 1
		}
		norm := 0.0
		for _, v := range vec {
			norm += v * v
		}
		if norm > 0 {
			norm = math.Sqrt(norm)
			for j := range vec {
				vec[j] /= norm
			}
		}
		out[i] = vec
	}
	return out, nil
}

func (f *fakeEmbedder) EmbedStringsHybrid(ctx context.Context, texts []string, opts ...embedding.Option) ([][]float64, []map[int]float64, error) {
	vecs, err := f.EmbedStrings(ctx, texts, opts...)
	return vecs, nil, err
}

func (f *fakeEmbedder) Dimensions() int64 { return int64(f.dim) }

func (f *fakeEmbedder) SupportStatus() embeddinginfra.SupportStatus {
	return embeddinginfra.SupportDense
}

var _ embeddinginfra.Embedder = (*fakeEmbedder)(nil)

func openSearchTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := ormpostgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	SetDefaultDB(db)
	return db
}

func makeDoc(id int64, content string, creatorID, docID int64, ext map[string]any) *schema.Document {
	if ext == nil {
		ext = map[string]any{}
	}
	ext["document_id"] = docID
	return &schema.Document{
		ID:      strconv.FormatInt(id, 10),
		Content: content,
		MetaData: map[string]any{
			document.MetaDataKeyCreatorID:       creatorID,
			document.MetaDataKeyExternalStorage: ext,
		},
	}
}

func docIDs(docs []*schema.Document) map[string]bool {
	out := map[string]bool{}
	for _, d := range docs {
		out[d.ID] = true
	}
	return out
}

func TestPGVectorStoreRetrieveVectorAndKeyword(t *testing.T) {
	db := openSearchTestDB(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	collection := fmt.Sprintf("opencoze_%d", suffix)
	defer db.Exec("DELETE FROM sys_knowledge_chunks WHERE collection_name = ?", collection)

	emb := &fakeEmbedder{dim: defaultPGDim}
	vecMgr, err := NewManager(&ManagerConfig{DB: db, Embedding: emb, StoreType: searchstore.TypeVectorStore, Mode: ModeVector})
	if err != nil {
		t.Fatalf("new vector manager: %v", err)
	}
	kwMgr, err := NewManager(&ManagerConfig{DB: db, StoreType: searchstore.TypeTextStore, Mode: ModeKeyword})
	if err != nil {
		t.Fatalf("new keyword manager: %v", err)
	}
	if vecMgr.GetType() != searchstore.TypeVectorStore || kwMgr.GetType() != searchstore.TypeTextStore {
		t.Fatalf("unexpected manager types: %v %v", vecMgr.GetType(), kwMgr.GetType())
	}

	docs := []*schema.Document{
		makeDoc(1, "我喜欢猫和狗", 100, 10, nil),
		makeDoc(2, "苹果香蕉水果", 100, 10, nil),
		makeDoc(3, "猫是一种可爱的动物", 101, 11, nil),
		makeDoc(4, "apple banana fruit", 101, 11, nil),
		makeDoc(5, "", 102, 12, map[string]any{"col_7": "special-token"}),
	}

	for _, mgr := range []searchstore.Manager{vecMgr, kwMgr} {
		if err := mgr.Create(ctx, &searchstore.CreateRequest{CollectionName: collection}); err != nil {
			t.Fatalf("create collection: %v", err)
		}
		ss, err := mgr.GetSearchStore(ctx, collection)
		if err != nil {
			t.Fatalf("get store: %v", err)
		}
		ids, err := ss.Store(ctx, docs, searchstore.WithIndexingFields([]string{"text_content"}))
		if err != nil {
			t.Fatalf("store docs: %v", err)
		}
		if len(ids) != len(docs) {
			t.Fatalf("expected %d ids, got %d", len(docs), len(ids))
		}
	}

	var count int64
	db.Raw("SELECT COUNT(*) FROM sys_knowledge_chunks WHERE collection_name = ?", collection).Scan(&count)
	if count != int64(len(docs)) {
		t.Fatalf("expected %d chunks in pg, got %d", len(docs), count)
	}

	// --- vector retrieve ---
	vStore, err := vecMgr.GetSearchStore(ctx, collection)
	if err != nil {
		t.Fatalf("vec store: %v", err)
	}
	vDocs, err := vStore.Retrieve(ctx, "猫", retriever.WithTopK(2))
	if err != nil {
		t.Fatalf("vector retrieve: %v", err)
	}
	if len(vDocs) != 2 {
		t.Fatalf("expected 2 vector docs, got %d", len(vDocs))
	}
	got := docIDs(vDocs)
	if !got["1"] || !got["3"] {
		t.Fatalf("expected cat docs 1 and 3, got %v", got)
	}
	if vDocs[0].Score() <= 0 || vDocs[0].Score() > 1 {
		t.Fatalf("unexpected normalized cosine score: %v", vDocs[0].Score())
	}
	if vDocs[0].MetaData[document.MetaDataKeyCreatorID].(int64) == 0 {
		t.Fatalf("creator_id missing on retrieved doc: %+v", vDocs[0].MetaData)
	}
	ext := vDocs[0].MetaData[document.MetaDataKeyExternalStorage].(map[string]any)
	if ext["document_id"] == nil {
		t.Fatalf("external storage document_id missing: %+v", ext)
	}

	// vector retrieve with DSL filter (document_id IN [11])
	dsl := &searchstore.DSL{Op: searchstore.OpIn, Field: "document_id", Value: []int64{11}}
	vDocsFiltered, err := vStore.Retrieve(ctx, "猫", retriever.WithTopK(5), retriever.WithDSLInfo(dsl.DSL()))
	if err != nil {
		t.Fatalf("vector retrieve filtered: %v", err)
	}
	if len(vDocsFiltered) != 2 || !docIDs(vDocsFiltered)["3"] || !docIDs(vDocsFiltered)["4"] {
		t.Fatalf("expected docs 3 and 4 (document_id=11), got %v", docIDs(vDocsFiltered))
	}

	// partitions filter
	vDocsPart, err := vStore.Retrieve(ctx, "猫", retriever.WithTopK(5), searchstore.WithRetrieverPartitionKey("document_id"), searchstore.WithPartitions([]string{"10"}))
	if err != nil {
		t.Fatalf("vector retrieve partitioned: %v", err)
	}
	if len(vDocsPart) != 2 || !docIDs(vDocsPart)["1"] || !docIDs(vDocsPart)["2"] {
		t.Fatalf("expected docs 1 and 2 for partition 10, got %v", docIDs(vDocsPart))
	}

	// --- keyword retrieve ---
	kStore, err := kwMgr.GetSearchStore(ctx, collection)
	if err != nil {
		t.Fatalf("kw store: %v", err)
	}
	kDocs, err := kStore.Retrieve(ctx, "猫", retriever.WithTopK(5))
	if err != nil {
		t.Fatalf("keyword retrieve: %v", err)
	}
	kgot := docIDs(kDocs)
	if len(kDocs) != 2 || !kgot["1"] || !kgot["3"] {
		t.Fatalf("expected keyword docs 1 and 3, got %v", kgot)
	}
	// keyword with DSL filter on document_id
	kDocsFiltered, err := kStore.Retrieve(ctx, "猫", retriever.WithTopK(5), retriever.WithDSLInfo(dsl.DSL()))
	if err != nil {
		t.Fatalf("keyword retrieve filtered: %v", err)
	}
	if len(kDocsFiltered) != 1 || kDocsFiltered[0].ID != "3" {
		t.Fatalf("expected keyword doc 3, got %v", docIDs(kDocsFiltered))
	}
	// keyword search on metadata column through MultiMatch
	multi := &searchstore.MultiMatch{Fields: []string{"col_7"}, Query: "special-token"}
	kDocsMM, err := kStore.Retrieve(ctx, "special-token", retriever.WithTopK(5), searchstore.WithMultiMatch(multi.Fields, multi.Query))
	if err != nil {
		t.Fatalf("keyword multimatch: %v", err)
	}
	if len(kDocsMM) != 1 || kDocsMM[0].ID != "5" {
		t.Fatalf("expected doc 5 from multimatch, got %v", docIDs(kDocsMM))
	}

	// --- delete ---
	if err := kStore.Delete(ctx, []string{"2", "4"}); err != nil {
		t.Fatalf("delete chunks: %v", err)
	}
	db.Raw("SELECT COUNT(*) FROM sys_knowledge_chunks WHERE collection_name = ?", collection).Scan(&count)
	if count != 3 {
		t.Fatalf("expected 3 chunks after delete, got %d", count)
	}
	// update existing doc (upsert on conflict) with different content
	if _, err := kStore.Store(ctx, []*schema.Document{makeDoc(1, "更新后的内容", 100, 10, nil)}); err != nil {
		t.Fatalf("upsert doc: %v", err)
	}
	updated, err := kStore.Retrieve(ctx, "更新后", retriever.WithTopK(5))
	if err != nil {
		t.Fatalf("retrieve updated: %v", err)
	}
	if len(updated) != 1 || updated[0].ID != "1" || updated[0].Content != "更新后的内容" {
		t.Fatalf("unexpected updated doc: %+v", updated)
	}

	// --- drop ---
	if err := vecMgr.Drop(ctx, &searchstore.DropRequest{CollectionName: collection}); err != nil {
		t.Fatalf("drop collection: %v", err)
	}
	db.Raw("SELECT COUNT(*) FROM sys_knowledge_chunks WHERE collection_name = ?", collection).Scan(&count)
	if count != 0 {
		t.Fatalf("expected 0 chunks after drop, got %d", count)
	}
}

func TestPGVectorHybridRRF(t *testing.T) {
	db := openSearchTestDB(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	collection := fmt.Sprintf("opencoze_%d", suffix)
	defer db.Exec("DELETE FROM sys_knowledge_chunks WHERE collection_name = ?", collection)

	emb := &fakeEmbedder{dim: defaultPGDim}
	hybridMgr, err := NewManager(&ManagerConfig{DB: db, Embedding: emb, StoreType: searchstore.TypeVectorStore, Mode: ModeHybrid})
	if err != nil {
		t.Fatalf("new hybrid manager: %v", err)
	}
	ss, err := hybridMgr.GetSearchStore(ctx, collection)
	if err != nil {
		t.Fatalf("get store: %v", err)
	}
	docs := []*schema.Document{
		makeDoc(1, "我喜欢猫和狗", 100, 10, nil),
		makeDoc(2, "苹果香蕉水果", 100, 10, nil),
		makeDoc(3, "猫是一种可爱的动物", 101, 11, nil),
		makeDoc(4, "apple banana fruit", 101, 11, nil),
	}
	if _, err := ss.Store(ctx, docs); err != nil {
		t.Fatalf("store: %v", err)
	}

	res, err := ss.Retrieve(ctx, "猫", retriever.WithTopK(3))
	if err != nil {
		t.Fatalf("hybrid retrieve: %v", err)
	}
	if len(res) == 0 || len(res) > 3 {
		t.Fatalf("unexpected hybrid result length: %d", len(res))
	}
	// Both vector and keyword channels should surface docs 1 and 3 as top hits.
	top := docIDs(res[:2])
	if !top["1"] || !top["3"] {
		t.Fatalf("expected top-2 to be docs 1 and 3, got %v", docIDs(res))
	}
	for i := 1; i < len(res); i++ {
		if res[i-1].Score() < res[i].Score() {
			t.Fatalf("hybrid results not sorted by RRF score: %v then %v", res[i-1].Score(), res[i].Score())
		}
	}
	// Check RRF score formula on the first result: 1/(60+rank_vec) + 1/(60+rank_kw)
	// The top doc should be rank 0 in at least one list, score >= 1/60.
	if res[0].Score() < 1.0/float64(rrfK) {
		t.Fatalf("unexpected RRF score %v", res[0].Score())
	}
}
