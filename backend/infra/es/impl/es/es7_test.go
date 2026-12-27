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

package es

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/elastic/go-elasticsearch/v7/esutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-studio/backend/infra/es"
)

type fakeBulkIndexer struct {
	items  []esutil.BulkIndexerItem
	bodies [][]byte
}

func (f *fakeBulkIndexer) Add(_ context.Context, item esutil.BulkIndexerItem) error {
	f.items = append(f.items, item)
	var body []byte
	if item.Body != nil {
		var err error
		body, err = io.ReadAll(item.Body)
		if err != nil {
			return err
		}
	}
	f.bodies = append(f.bodies, body)
	return nil
}

func (f *fakeBulkIndexer) Close(context.Context) error { return nil }

func (f *fakeBulkIndexer) Stats() esutil.BulkIndexerStats { return esutil.BulkIndexerStats{} }

func TestES7BulkIndexerAddPreservesBody(t *testing.T) {
	fake := &fakeBulkIndexer{}
	indexer := &es7BulkIndexer{bi: fake}

	payload := `{"text_content":"hello","creator_id":1}`
	err := indexer.Add(context.Background(), es.BulkIndexerItem{
		Index:      "coze_resource",
		Action:     "index",
		DocumentID: "doc-1",
		Body:       bytes.NewReader([]byte(payload)),
	})
	require.NoError(t, err)
	require.Len(t, fake.items, 1)

	item := fake.items[0]
	assert.Equal(t, "coze_resource", item.Index)
	assert.Equal(t, "index", item.Action)
	assert.Equal(t, "doc-1", item.DocumentID)
	assert.JSONEq(t, payload, string(fake.bodies[0]))
}
