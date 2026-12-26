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

package variableaggregator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/internal/schema"
	"github.com/coze-dev/coze-studio/backend/pkg/ctxcache"
)

func TestVariableSelectFollowsGroupOrder(t *testing.T) {
	ctx := ctxcache.Init(context.Background())

	cfg := &Config{
		MergeStrategy: FirstNotNullValue,
		GroupLen: map[string]int{
			"GroupA": 2,
			"GroupB": 1,
		},
		GroupOrder: []string{"GroupB", "GroupA"},
	}

	node, err := cfg.Build(ctx, &schema.NodeSchema{Key: "va"})
	require.NoError(t, err)

	va, ok := node.(*VariableAggregator)
	require.True(t, ok)

	out, err := va.Invoke(ctx, map[string]any{
		"GroupA": map[string]any{"0": nil, "1": "a"},
		"GroupB": map[string]any{"0": "b"},
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"GroupA": "a", "GroupB": "b"}, out)

	cbOut, err := va.ToCallbackOutput(ctx, out)
	require.NoError(t, err)
	assert.Equal(t, []any{0, 1}, cbOut.Extra["variable_select"])
}
