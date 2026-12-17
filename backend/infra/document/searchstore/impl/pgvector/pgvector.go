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

// Package pgvector implements searchstore.Manager/SearchStore on top of
// PostgreSQL with pgvector (vector similarity) and pg_trgm (full-text
// keyword search), replacing both Milvus and Elasticsearch.
package pgvector

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/cloudwego/eino/components/indexer"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/document"
	"github.com/coze-dev/coze-studio/backend/infra/document/searchstore"
	"github.com/coze-dev/coze-studio/backend/infra/embedding"
	"github.com/coze-dev/coze-studio/backend/pkg/envkey"
)

const (
	defaultTopK    = 4
	batchSize      = 100
	rrfK           = 60
	defaultPGDim   = 1536
	metadataCKeyID = "creator_id"
)

// Search modes supported by the store.
const (
	ModeVector  = "vector"
	ModeKeyword = "keyword"
	ModeHybrid  = "hybrid"
)

var (
	defaultDBMu sync.RWMutex
	defaultDB   *gorm.DB
)

// SetDefaultDB injects the shared DB connection used by the pgvector managers.
func SetDefaultDB(db *gorm.DB) {
	defaultDBMu.Lock()
	defaultDB = db
	defaultDBMu.Unlock()
}

// DefaultDB returns the shared DB connection injected via SetDefaultDB.
func DefaultDB() (*gorm.DB, error) {
	defaultDBMu.RLock()
	db := defaultDB
	defaultDBMu.RUnlock()
	if db != nil {
		return db, nil
	}
	return nil, fmt.Errorf("[pgvector] db is nil, call SetDefaultDB first")
}

type ManagerConfig struct {
	DB        *gorm.DB
	Embedding embedding.Embedder
	StoreType searchstore.SearchStoreType
	Mode      string
	Dim       int
}

func NewManager(cfg *ManagerConfig) (searchstore.Manager, error) {
	if cfg == nil || cfg.DB == nil {
		return nil, fmt.Errorf("[pgvector] db is required")
	}
	if cfg.StoreType == "" {
		cfg.StoreType = searchstore.TypeVectorStore
	}
	if cfg.Mode == "" {
		if cfg.StoreType == searchstore.TypeTextStore {
			cfg.Mode = ModeKeyword
		} else {
			cfg.Mode = ModeVector
		}
	}
	switch cfg.Mode {
	case ModeVector, ModeKeyword, ModeHybrid:
	default:
		return nil, fmt.Errorf("[pgvector] unknown search mode: %s", cfg.Mode)
	}
	if cfg.Dim == 0 {
		cfg.Dim = envkey.GetIntD("PGVECTOR_DIM", defaultPGDim)
	}
	if cfg.StoreType == searchstore.TypeVectorStore && cfg.Embedding == nil {
		return nil, fmt.Errorf("[pgvector] embedding is required for vector manager")
	}
	return &pgManager{cfg: cfg}, nil
}

// NewVectorManager is a convenience constructor for the vector store manager.
// Search mode defaults to vector, or hybrid when PGVECTOR_SEARCH_MODE=hybrid.
func NewVectorManager(db *gorm.DB, emb embedding.Embedder) (searchstore.Manager, error) {
	mode := envkey.GetStringD("PGVECTOR_SEARCH_MODE", ModeVector)
	return NewManager(&ManagerConfig{
		DB:        db,
		Embedding: emb,
		StoreType: searchstore.TypeVectorStore,
		Mode:      mode,
	})
}

// NewKeywordManager is a convenience constructor for the pg_trgm text store.
func NewKeywordManager(db *gorm.DB) (searchstore.Manager, error) {
	return NewManager(&ManagerConfig{
		DB:        db,
		StoreType: searchstore.TypeTextStore,
		Mode:      ModeKeyword,
	})
}

type pgManager struct {
	cfg *ManagerConfig
}

func (m *pgManager) Create(ctx context.Context, req *searchstore.CreateRequest) error {
	if req == nil || req.CollectionName == "" {
		return fmt.Errorf("[pgvector] create collection: invalid request")
	}
	// Collections are logical partitions of sys_knowledge_chunks, so creation
	// is a no-op (the table and indexes are managed by infra_schema.sql).
	return nil
}

func (m *pgManager) Drop(ctx context.Context, req *searchstore.DropRequest) error {
	if req == nil || req.CollectionName == "" {
		return fmt.Errorf("[pgvector] drop collection: invalid request")
	}
	return m.cfg.DB.WithContext(ctx).Exec(
		"DELETE FROM sys_knowledge_chunks WHERE collection_name = ?", req.CollectionName).Error
}

func (m *pgManager) GetType() searchstore.SearchStoreType {
	return m.cfg.StoreType
}

func (m *pgManager) GetSearchStore(ctx context.Context, collectionName string) (searchstore.SearchStore, error) {
	if collectionName == "" {
		return nil, fmt.Errorf("[pgvector] collection name is empty")
	}
	return &pgStore{cfg: m.cfg, collectionName: collectionName}, nil
}

type pgStore struct {
	cfg            *ManagerConfig
	collectionName string
}

// ---------- write / delete ----------

func (s *pgStore) Store(ctx context.Context, docs []*schema.Document, opts ...indexer.Option) (ids []string, err error) {
	if len(docs) == 0 {
		return nil, nil
	}
	implOpts := indexer.GetImplSpecificOptions(&searchstore.IndexerOptions{}, opts...)
	defer func() {
		if err != nil && implOpts.ProgressBar != nil {
			implOpts.ProgressBar.ReportError(err)
		}
	}()

	knowledgeID := parseKnowledgeID(s.collectionName)

	type row struct {
		id          int64
		knowledgeID int64
		documentID  int64
		content     string
		metadata    string
		embedding   string
	}
	rows := make([]*row, 0, len(docs))
	texts := make([]string, 0, len(docs))
	textRows := make([]int, 0, len(docs))

	for _, doc := range docs {
		if doc == nil {
			continue
		}
		id, perr := strconv.ParseInt(doc.ID, 10, 64)
		if perr != nil {
			return nil, fmt.Errorf("[pgvector] parse doc id %q failed: %w", doc.ID, perr)
		}
		if doc.MetaData == nil {
			return nil, fmt.Errorf("[pgvector] doc %s meta data is nil", doc.ID)
		}
		creatorID, cerr := document.GetDocumentCreatorID(doc)
		if cerr != nil {
			return nil, fmt.Errorf("[pgvector] doc %s creator_id invalid: %w", doc.ID, cerr)
		}

		meta := map[string]any{metadataCKeyID: creatorID}
		var docID int64
		searchParts := make([]string, 0)
		if ext, ok := doc.MetaData[document.MetaDataKeyExternalStorage].(map[string]any); ok {
			for k, v := range ext {
				if k == metadataCKeyID {
					continue
				}
				meta[k] = normalizeMetaValue(v)
				if k == "document_id" {
					docID = toInt64(v)
				}
				if sv, ok := scalarToString(v); ok {
					searchParts = append(searchParts, sv)
				}
			}
		}
		// Guard against missing document_id: try direct metadata key.
		if docID == 0 {
			if v, ok := doc.MetaData["document_id"]; ok {
				docID = toInt64(v)
				if _, exists := meta["document_id"]; !exists {
					meta["document_id"] = normalizeMetaValue(v)
				}
			}
		}
		content := doc.Content
		searchText := content
		if searchText == "" {
			searchText = strings.Join(searchParts, " ")
		}
		metaJSON, merr := json.Marshal(meta)
		if merr != nil {
			return nil, fmt.Errorf("[pgvector] marshal metadata failed: %w", merr)
		}
		rows = append(rows, &row{
			id:          id,
			knowledgeID: knowledgeID,
			documentID:  docID,
			content:     searchText,
			metadata:    string(metaJSON),
		})
		ids = append(ids, doc.ID)
		if s.cfg.Embedding != nil && strings.TrimSpace(searchText) != "" {
			texts = append(texts, searchText)
			textRows = append(textRows, len(rows)-1)
		}
	}

	// Embed in batches.
	dim := s.cfg.Dim
	for start := 0; start < len(texts); start += batchSize {
		end := start + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		vecs, eerr := s.cfg.Embedding.EmbedStrings(ctx, texts[start:end])
		if eerr != nil {
			return nil, fmt.Errorf("[pgvector] embed failed: %w", eerr)
		}
		if len(vecs) != end-start {
			return nil, fmt.Errorf("[pgvector] embed returned %d vectors, expected %d", len(vecs), end-start)
		}
		for i, vec := range vecs {
			if len(vec) != dim {
				return nil, fmt.Errorf("[pgvector] embedding dimension mismatch: got %d, expected %d (check PGVECTOR_DIM)", len(vec), dim)
			}
			rows[textRows[start+i]].embedding = formatVector(vec)
		}
	}

	// Upsert rows.
	txErr := s.cfg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, r := range rows {
			var embVal interface{}
			if r.embedding != "" {
				embVal = r.embedding
			}
			if err := tx.Exec(`
				INSERT INTO sys_knowledge_chunks (id, collection_name, knowledge_id, document_id, content, metadata, embedding, created_at)
				VALUES (?, ?, ?, ?, ?, ?::jsonb, ?::vector, NOW())
				ON CONFLICT (id) DO UPDATE SET
					collection_name = EXCLUDED.collection_name,
					knowledge_id = EXCLUDED.knowledge_id,
					document_id = EXCLUDED.document_id,
					content = EXCLUDED.content,
					metadata = EXCLUDED.metadata,
					embedding = COALESCE(EXCLUDED.embedding, sys_knowledge_chunks.embedding)
			`, r.id, s.collectionName, r.knowledgeID, r.documentID, r.content, r.metadata, embVal).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if txErr != nil {
		return nil, fmt.Errorf("[pgvector] upsert chunks failed: %w", txErr)
	}
	if implOpts.ProgressBar != nil {
		if err = implOpts.ProgressBar.AddN(len(rows)); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (s *pgStore) Delete(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	intIDs := make([]int64, 0, len(ids))
	for _, sid := range ids {
		id, err := strconv.ParseInt(sid, 10, 64)
		if err != nil {
			// Ignore ids that are not the slice id format; also clean any matching text? Return error like milvus.
			return fmt.Errorf("[pgvector] parse id %q failed: %w", sid, err)
		}
		intIDs = append(intIDs, id)
	}
	return s.cfg.DB.WithContext(ctx).Exec(
		"DELETE FROM sys_knowledge_chunks WHERE collection_name = ? AND id IN ?",
		s.collectionName, intIDs).Error
}

// ---------- retrieve ----------

type scannedDoc struct {
	ID       int64   `gorm:"column:id"`
	Content  string  `gorm:"column:content"`
	Metadata string  `gorm:"column:metadata"`
	Score    float64 `gorm:"column:score"`
}

func (s *pgStore) Retrieve(ctx context.Context, query string, opts ...retriever.Option) ([]*schema.Document, error) {
	options := retriever.GetCommonOptions(&retriever.Options{TopK: ptrInt(defaultTopK)}, opts...)
	implOpts := retriever.GetImplSpecificOptions(&searchstore.RetrieverOptions{}, opts...)
	topK := defaultTopK
	if options.TopK != nil && *options.TopK > 0 {
		topK = *options.TopK
	}
	filter, err := s.buildFilter(options.DSLInfo, implOpts)
	if err != nil {
		return nil, err
	}

	switch s.cfg.Mode {
	case ModeKeyword:
		return s.retrieveKeyword(ctx, query, filter, topK, implOpts.MultiMatch)
	case ModeHybrid:
		vecDocs, err := s.retrieveVector(ctx, query, filter, topK*2)
		if err != nil {
			return nil, err
		}
		kwDocs, err := s.retrieveKeyword(ctx, query, filter, topK*2, implOpts.MultiMatch)
		if err != nil {
			return nil, err
		}
		return fuseRRF(vecDocs, kwDocs, topK), nil
	default:
		return s.retrieveVector(ctx, query, filter, topK)
	}
}

type sqlFilter struct {
	clause string
	args   []interface{}
}

// addArg appends an argument and returns a GORM-style "?" placeholder. GORM
// rewrites "?" into the PostgreSQL $N form according to the final arg order.
func (f *sqlFilter) addArg(v interface{}) string {
	f.args = append(f.args, v)
	return "?"
}

func (s *pgStore) buildFilter(dslInfo map[string]any, implOpts *searchstore.RetrieverOptions) (*sqlFilter, error) {
	f := &sqlFilter{}
	f.clause = "collection_name = " + f.addArg(s.collectionName)
	if implOpts != nil && len(implOpts.Partitions) > 0 {
		ids := make([]int64, 0, len(implOpts.Partitions))
		for _, p := range implOpts.Partitions {
			if id, err := strconv.ParseInt(p, 10, 64); err == nil {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			ph := make([]string, 0, len(ids))
			for _, id := range ids {
				ph = append(ph, f.addArg(id))
			}
			f.clause += " AND document_id IN (" + strings.Join(ph, ", ") + ")"
		}
	}
	if dslInfo == nil {
		return f, nil
	}
	dsl, err := searchstore.LoadDSL(dslInfo)
	if err != nil {
		return nil, err
	}
	if dsl == nil {
		return f, nil
	}
	expr, err := s.dsl2SQL(dsl, f)
	if err != nil {
		return nil, err
	}
	if expr != "" {
		f.clause += " AND (" + expr + ")"
	}
	return f, nil
}

func fieldExpr(field string) string {
	switch field {
	case "id", "document_id", "knowledge_id", "creator_id":
		if field == "creator_id" {
			return "(metadata->>'creator_id')::bigint"
		}
		return field
	case "text_content":
		return "content"
	default:
		return "(metadata->>'" + strings.ReplaceAll(field, "'", "''") + "')"
	}
}

func (s *pgStore) dsl2SQL(d *searchstore.DSL, f *sqlFilter) (string, error) {
	if d == nil {
		return "", nil
	}
	switch d.Op {
	case searchstore.OpAnd, searchstore.OpOr:
		sub, ok := d.Value.([]*searchstore.DSL)
		if !ok {
			return "", fmt.Errorf("[pgvector] invalid sub dsl for op=%s", d.Op)
		}
		parts := make([]string, 0, len(sub))
		for _, item := range sub {
			str, err := s.dsl2SQL(item, f)
			if err != nil {
				return "", err
			}
			if str != "" {
				parts = append(parts, "("+str+")")
			}
		}
		if len(parts) == 0 {
			return "", nil
		}
		if d.Op == searchstore.OpAnd {
			return strings.Join(parts, " AND "), nil
		}
		return strings.Join(parts, " OR "), nil
	case searchstore.OpEq:
		return fieldExpr(d.Field) + " = " + f.addArg(d.Value), nil
	case searchstore.OpNe:
		return fieldExpr(d.Field) + " <> " + f.addArg(d.Value), nil
	case searchstore.OpLike:
		return fieldExpr(d.Field) + "::text ILIKE " + f.addArg("%"+fmt.Sprint(d.Value)+"%"), nil
	case searchstore.OpIn:
		vals := sliceValues(d.Value)
		if len(vals) == 0 {
			return "1 = 0", nil
		}
		ph := make([]string, 0, len(vals))
		for _, v := range vals {
			ph = append(ph, f.addArg(v))
		}
		return fieldExpr(d.Field) + " IN (" + strings.Join(ph, ", ") + ")", nil
	default:
		return "", fmt.Errorf("[pgvector] unknown dsl op: %s", d.Op)
	}
}

func (s *pgStore) retrieveVector(ctx context.Context, query string, filter *sqlFilter, topK int) ([]*schema.Document, error) {
	if s.cfg.Embedding == nil {
		return nil, fmt.Errorf("[pgvector] embedding is not configured")
	}
	if strings.TrimSpace(query) == "" {
		return []*schema.Document{}, nil
	}
	vecs, err := s.cfg.Embedding.EmbedStrings(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("[pgvector] embed query failed: %w", err)
	}
	if len(vecs) != 1 || len(vecs[0]) != s.cfg.Dim {
		return nil, fmt.Errorf("[pgvector] query embedding dimension mismatch: got %d, expected %d", len(vecs[0]), s.cfg.Dim)
	}
	qv := formatVector(vecs[0])

	args := make([]interface{}, 0, len(filter.args)+1)
	args = append(args, qv)
	args = append(args, filter.args...)

	sql := fmt.Sprintf(`
		SELECT id, content, metadata::text AS metadata,
		       1 - (embedding <=> ?::vector) AS score
		FROM sys_knowledge_chunks
		WHERE %s AND embedding IS NOT NULL
		ORDER BY embedding <=> ?::vector
		LIMIT %d
	`, filter.clause, topK)
	// The first "?" (in the SELECT list) comes before the ORDER BY "?" and
	// after the WHERE placeholders in textual order, so args must be ordered:
	// WHERE args, then SELECT score arg, then ORDER BY arg.
	// Placeholder textual order: SELECT score (qv), WHERE filter args, ORDER BY (qv).
	orderedArgs := make([]interface{}, 0, len(filter.args)+2)
	orderedArgs = append(orderedArgs, qv)
	orderedArgs = append(orderedArgs, filter.args...)
	orderedArgs = append(orderedArgs, qv)
	args = orderedArgs

	var rows []scannedDoc
	if err := s.cfg.DB.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("[pgvector] vector retrieve failed: %w", err)
	}
	docs := make([]*schema.Document, 0, len(rows))
	for _, r := range rows {
		doc, err := scannedToDoc(r)
		if err != nil {
			return nil, err
		}
		// Cosine similarity in [-1,1] -> normalize to [0,1] like the Milvus adapter.
		score := (r.Score + 1) / 2
		if score < 0 {
			score = 0
		}
		if score > 1 {
			score = 1
		}
		doc.WithScore(score)
		docs = append(docs, doc)
	}
	return docs, nil
}

// retrieveKeyword performs token-based keyword matching over pg_trgm/ILIKE.
// Elasticsearch's analyzer/BM25 is not available with plain PostgreSQL, so the
// query is split into words (ASCII) and CJK bigrams, candidates matching any
// term are fetched with a capped limit, then reranked in Go by term coverage
// and trigram similarity. This restores practical full-text recall for natural
// language queries (the previous implementation required the whole sentence to
// appear as one contiguous substring).
func (s *pgStore) retrieveKeyword(ctx context.Context, query string, filter *sqlFilter, topK int, multiMatch *searchstore.MultiMatch) ([]*schema.Document, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []*schema.Document{}, nil
	}
	terms := tokenizeQuery(q)
	if len(terms) == 0 {
		terms = []string{strings.ToLower(q)}
	}

	var fields []string
	if multiMatch != nil && len(multiMatch.Fields) > 0 {
		fields = multiMatch.Fields
	} else {
		fields = []string{"content", "metadata::text"}
	}
	fieldSQL := make([]string, 0, len(fields))
	for _, f := range fields {
		switch f {
		case "metadata::text":
			fieldSQL = append(fieldSQL, "metadata::text")
		case "content", "text_content":
			fieldSQL = append(fieldSQL, "content")
		default:
			fieldSQL = append(fieldSQL, fieldExpr(f)+"::text")
		}
	}

	// Build the OR-of-terms condition. Each term repeats once per field; args are
	// ordered to match the "?" placeholders in textual order (SELECT first).
	termConds := make([]string, 0, len(terms))
	termArgs := make([]interface{}, 0, len(terms)*len(fieldSQL))
	for _, term := range terms {
		parts := make([]string, 0, len(fieldSQL))
		for range fieldSQL {
			parts = append(parts, "?")
			termArgs = append(termArgs, term)
		}
		// e.g. "content ILIKE '%' || ? || '%' OR metadata::text ILIKE '%' || ? || '%'"
		for i := range fieldSQL {
			if i == 0 {
				parts[i] = fieldSQL[i] + " ILIKE '%' || " + parts[i] + " || '%'"
			} else {
				parts[i] = fieldSQL[i] + " ILIKE '%' || " + parts[i] + " || '%'"
			}
		}
		termConds = append(termConds, "("+strings.Join(parts, " OR ")+")")
	}

	args := make([]interface{}, 0, 2+len(filter.args)+len(termArgs))
	args = append(args, q, q) // SELECT similarity(content, ?), similarity(metadata::text, ?)
	args = append(args, filter.args...)
	args = append(args, termArgs...)

	candidateLimit := topK * 20
	if candidateLimit < 100 {
		candidateLimit = 100
	}
	if candidateLimit > 500 {
		candidateLimit = 500
	}
	sql := fmt.Sprintf(`
		SELECT id, content, metadata::text AS metadata,
		       GREATEST(similarity(content, ?), similarity(metadata::text, ?)) AS score
		FROM sys_knowledge_chunks
		WHERE %s AND (%s)
		ORDER BY score DESC, id ASC
		LIMIT %d
	`, filter.clause, strings.Join(termConds, " OR "), candidateLimit)

	var rows []scannedDoc
	if err := s.cfg.DB.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("[pgvector] keyword retrieve failed: %w", err)
	}
	docs := make([]*schema.Document, 0, len(rows))
	for _, r := range rows {
		doc, err := scannedToDoc(r)
		if err != nil {
			return nil, err
		}
		doc.WithScore(r.Score)
		docs = append(docs, doc)
	}

	// Rerank by term coverage (dominant) + trigram similarity.
	full := strings.ToLower(q)
	type ranked struct {
		doc   *schema.Document
		score float64
	}
	rankedDocs := make([]ranked, 0, len(docs))
	for _, doc := range docs {
		text := strings.ToLower(doc.Content + "\n" + fmt.Sprint(doc.MetaData))
		matched := 0
		for _, t := range terms {
			if strings.Contains(text, t) {
				matched++
			}
		}
		coverage := float64(matched) / float64(len(terms))
		score := coverage*0.8 + doc.Score()*0.2
		if matched > 0 && strings.Contains(text, full) {
			score += 0.05
		}
		rankedDocs = append(rankedDocs, ranked{doc: doc, score: score})
	}
	sort.SliceStable(rankedDocs, func(i, j int) bool {
		if rankedDocs[i].score == rankedDocs[j].score {
			return rankedDocs[i].doc.ID < rankedDocs[j].doc.ID
		}
		return rankedDocs[i].score > rankedDocs[j].score
	})
	if len(rankedDocs) > topK {
		rankedDocs = rankedDocs[:topK]
	}
	out := make([]*schema.Document, 0, len(rankedDocs))
	for _, r := range rankedDocs {
		r.doc.WithScore(r.score)
		out = append(out, r.doc)
	}
	return out, nil
}

var keywordStopWords = map[string]struct{}{
	// English
	"a": {}, "an": {}, "the": {}, "is": {}, "are": {}, "was": {}, "were": {}, "be": {}, "been": {},
	"am": {}, "do": {}, "does": {}, "did": {}, "what": {}, "which": {}, "who": {}, "whom": {}, "whose": {},
	"when": {}, "where": {}, "why": {}, "how": {}, "and": {}, "or": {}, "but": {}, "if": {}, "then": {},
	"for": {}, "of": {}, "in": {}, "on": {}, "at": {}, "to": {}, "from": {}, "by": {}, "with": {},
	"about": {}, "into": {}, "over": {}, "as": {}, "this": {}, "that": {}, "these": {}, "those": {},
	"it": {}, "its": {}, "we": {}, "you": {}, "your": {}, "our": {}, "they": {}, "their": {}, "please": {},
	"can": {}, "could": {}, "should": {}, "would": {}, "will": {}, "shall": {}, "may": {}, "might": {},
	// Chinese (bigrams / single chars commonly used as function words)
	"什么": {}, "怎么": {}, "如何": {}, "为什么": {}, "请问": {}, "可以": {}, "是否": {}, "哪些": {}, "哪里": {},
	"哪个": {}, "这个": {}, "那个": {}, "我们": {}, "你们": {}, "他们": {}, "以及": {}, "或者": {}, "但是": {},
	"因为": {}, "所以": {}, "如果": {}, "关于": {}, "一下": {}, "一个": {}, "一些": {}, "的是": {}, "是的": {},
	"了": {}, "的": {}, "吗": {}, "呢": {}, "吧": {}, "啊": {}, "和": {}, "与": {}, "及": {}, "或": {},
}

// tokenizeQuery splits a natural-language query into searchable terms:
// ASCII alphanumeric words and CJK bigrams (single CJK char kept as-is),
// lowercased, deduplicated and with common stop words removed.
func tokenizeQuery(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	seen := make(map[string]struct{})
	terms := make([]string, 0, 16)
	add := func(t string) {
		if t == "" || len([]rune(t)) > 64 {
			return
		}
		if _, stop := keywordStopWords[t]; stop {
			return
		}
		if _, ok := seen[t]; ok {
			return
		}
		seen[t] = struct{}{}
		terms = append(terms, t)
	}

	isCJK := func(r rune) bool {
		return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) ||
			(r >= 0x3040 && r <= 0x30FF) || (r >= 0xF900 && r <= 0xFAFF)
	}
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
	}

	runes := []rune(q)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case isCJK(r):
			j := i
			for j < len(runes) && isCJK(runes[j]) {
				j++
			}
			seg := runes[i:j]
			if len(seg) == 1 {
				add(string(seg))
			} else {
				for k := 0; k+1 < len(seg); k++ {
					add(string(seg[k : k+2]))
				}
			}
			i = j
		case isWord(r):
			j := i
			for j < len(runes) && isWord(runes[j]) && !isCJK(runes[j]) {
				j++
			}
			tok := string(runes[i:j])
			if len([]rune(tok)) >= 2 {
				add(tok)
			}
			i = j
		default:
			i++
		}
	}
	if len(terms) > 32 {
		terms = terms[:32]
	}
	return terms
}

// fuseRRF merges vector and keyword result lists using Reciprocal Rank Fusion:
// score(doc) = sum over lists of 1/(60 + rank), rank starts from 0.
func fuseRRF(vecDocs, kwDocs []*schema.Document, topK int) []*schema.Document {
	scores := map[string]float64{}
	docs := map[string]*schema.Document{}
	add := func(list []*schema.Document) {
		for rank, d := range list {
			if d == nil {
				continue
			}
			scores[d.ID] += 1.0 / float64(rrfK+rank)
			if _, ok := docs[d.ID]; !ok {
				docs[d.ID] = d
			}
		}
	}
	add(vecDocs)
	add(kwDocs)
	out := make([]*schema.Document, 0, len(docs))
	for id, d := range docs {
		d.WithScore(scores[id])
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score() != out[j].Score() {
			return out[i].Score() > out[j].Score()
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > topK {
		out = out[:topK]
	}
	return out
}

func scannedToDoc(r scannedDoc) (*schema.Document, error) {
	meta := map[string]any{}
	if r.Metadata != "" {
		if err := json.Unmarshal([]byte(r.Metadata), &meta); err != nil {
			return nil, fmt.Errorf("[pgvector] unmarshal metadata failed: %w", err)
		}
	}
	var creatorID int64
	if v, ok := meta[metadataCKeyID]; ok {
		creatorID = toInt64(v)
		delete(meta, metadataCKeyID)
	}
	return &schema.Document{
		ID:      strconv.FormatInt(r.ID, 10),
		Content: r.Content,
		MetaData: map[string]any{
			document.MetaDataKeyCreatorID:       creatorID,
			document.MetaDataKeyExternalStorage: meta,
		},
	}, nil
}

// ---------- helpers ----------

func ptrInt(v int) *int { return &v }

func formatVector(vec []float64) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
	}
	b.WriteByte(']')
	return b.String()
}

func parseKnowledgeID(collectionName string) int64 {
	idx := strings.LastIndex(collectionName, "_")
	if idx < 0 || idx == len(collectionName)-1 {
		return 0
	}
	id, err := strconv.ParseInt(collectionName[idx+1:], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func scalarToString(v interface{}) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case []byte:
		return string(val), true
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprint(val), true
	default:
		return "", false
	}
}

func toInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int:
		return int64(val)
	case int8:
		return int64(val)
	case int16:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	case uint:
		return int64(val)
	case uint8:
		return int64(val)
	case uint16:
		return int64(val)
	case uint32:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return int64(val)
	case float64:
		return int64(val)
	case json.Number:
		i, _ := val.Int64()
		return i
	case string:
		i, _ := strconv.ParseInt(val, 10, 64)
		return i
	default:
		return 0
	}
}

func normalizeMetaValue(v interface{}) interface{} {
	switch val := v.(type) {
	case int:
		return int64(val)
	case int8:
		return int64(val)
	case int16:
		return int64(val)
	case int32:
		return int64(val)
	case uint:
		return int64(val)
	case uint8:
		return int64(val)
	case uint16:
		return int64(val)
	case uint32:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return float64(val)
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i
		}
		if f, err := val.Float64(); err == nil {
			return f
		}
		return val.String()
	default:
		return v
	}
}

func sliceValues(v interface{}) []interface{} {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return []interface{}{v}
	}
	out := make([]interface{}, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out = append(out, rv.Index(i).Interface())
	}
	return out
}

var (
	_ searchstore.Manager     = (*pgManager)(nil)
	_ searchstore.SearchStore = (*pgStore)(nil)
)
