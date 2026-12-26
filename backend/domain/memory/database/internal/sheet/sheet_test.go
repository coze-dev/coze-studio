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

package sheet

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/coze-dev/coze-studio/backend/domain/memory/database/entity"
	"github.com/coze-dev/coze-studio/backend/infra/storage"
	"github.com/coze-dev/coze-studio/backend/pkg/errorx"
	"github.com/coze-dev/coze-studio/backend/types/errno"
)

type fakeStorage struct {
	storage.Storage
	object []byte
}

func (f *fakeStorage) GetObject(_ context.Context, _ string) ([]byte, error) {
	return f.object, nil
}

func TestGetLocalSheetMetaCSVWithinLimit(t *testing.T) {
	parser := &TosTableParser{
		TosURI:  "dataset/sample.csv",
		TosServ: &fakeStorage{object: []byte("a,b\n1,2\n3,4\n")},
	}

	meta, err := parser.getLocalSheetMeta(context.Background(), 3)
	assert.NoError(t, err)
	assert.NotNil(t, meta)
	assert.Equal(t, "csv", meta.ExtensionName)
	assert.Equal(t, []string{"default"}, meta.SheetsNameList)
	assert.Equal(t, []int{3}, meta.SheetsRowCount)
	assert.Len(t, meta.RawLines, 3)
}

func TestGetLocalSheetMetaCSVRowCountExceedsLimit(t *testing.T) {
	parser := &TosTableParser{
		TosURI:  "dataset/sample.csv",
		TosServ: &fakeStorage{object: []byte("a,b\n1,2\n3,4\n")},
	}

	meta, err := parser.getLocalSheetMeta(context.Background(), 2)
	assert.Nil(t, meta)
	assert.Error(t, err)

	var statusErr errorx.StatusError
	if assert.True(t, errors.As(err, &statusErr)) {
		assert.Equal(t, int32(errno.ErrMemoryDatabaseSheetRowCountExceed), statusErr.Code())
	}
}

func TestGetTableDataBySheetIDxCSVRowCountExceedsLimit(t *testing.T) {
	parser := &TosTableParser{
		TosURI:  "dataset/sample.csv",
		TosServ: &fakeStorage{object: []byte("a,b\n1,2\n3,4\n")},
	}

	data, extra, err := parser.GetTableDataBySheetIDx(context.Background(), entity.TableReaderMeta{
		TosMaxLine: 2,
	})
	assert.Error(t, err)
	assert.Nil(t, data)
	assert.Nil(t, extra)

	var statusErr errorx.StatusError
	if assert.True(t, errors.As(err, &statusErr)) {
		assert.Equal(t, int32(errno.ErrMemoryDatabaseSheetRowCountExceed), statusErr.Code())
	}
}
