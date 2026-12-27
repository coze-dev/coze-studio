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

package variable

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/compose"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-studio/backend/api/model/data/variable/kvmemory"
	"github.com/coze-dev/coze-studio/backend/api/model/data/variable/project_memory"
	crossvariables "github.com/coze-dev/coze-studio/backend/crossdomain/variables"
	variablesModel "github.com/coze-dev/coze-studio/backend/crossdomain/variables/model"
)

type fakeVariablesSVC struct {
	crossvariables.Variables
	items []*kvmemory.KVItem
}

func (f *fakeVariablesSVC) GetVariableChannelInstance(_ context.Context,
	_ *variablesModel.UserVariableMeta, _ []string, _ *project_memory.VariableChannel,
) ([]*kvmemory.KVItem, error) {
	return f.items, nil
}

func TestVarStoreGetIntegerVariable(t *testing.T) {
	prev := crossvariables.DefaultSVC()
	t.Cleanup(func() {
		crossvariables.SetDefaultSVC(prev)
	})

	appID := int64(123)
	opts := WithStoreInfo(StoreInfo{AppID: &appID})

	t.Run("parses positive integer", func(t *testing.T) {
		crossvariables.SetDefaultSVC(&fakeVariablesSVC{items: []*kvmemory.KVItem{{
			Keyword: "count",
			Value:   "42",
			Schema:  `{"type":"integer"}`,
		}}})

		got, err := newAppVarStore().Get(context.Background(), compose.FieldPath{"count"}, opts)
		require.NoError(t, err)
		assert.Equal(t, int64(42), got)
	})

	t.Run("parses negative integer", func(t *testing.T) {
		crossvariables.SetDefaultSVC(&fakeVariablesSVC{items: []*kvmemory.KVItem{{
			Keyword: "offset",
			Value:   "-7",
			Schema:  `{"type":"integer"}`,
		}}})

		got, err := newAppVarStore().Get(context.Background(), compose.FieldPath{"offset"}, opts)
		require.NoError(t, err)
		assert.Equal(t, int64(-7), got)
	})

	t.Run("parses 64-bit integer", func(t *testing.T) {
		crossvariables.SetDefaultSVC(&fakeVariablesSVC{items: []*kvmemory.KVItem{{
			Keyword: "big",
			Value:   "9223372036854775807",
			Schema:  `{"type":"integer"}`,
		}}})

		got, err := newAppVarStore().Get(context.Background(), compose.FieldPath{"big"}, opts)
		require.NoError(t, err)
		assert.Equal(t, int64(9223372036854775807), got)
	})

	t.Run("rejects non-integer value", func(t *testing.T) {
		crossvariables.SetDefaultSVC(&fakeVariablesSVC{items: []*kvmemory.KVItem{{
			Keyword: "count",
			Value:   "not-a-number",
			Schema:  `{"type":"integer"}`,
		}}})

		_, err := newAppVarStore().Get(context.Background(), compose.FieldPath{"count"}, opts)
		assert.Error(t, err)
	})
}
