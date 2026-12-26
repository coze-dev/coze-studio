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

package nodes

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTemplateMalformedPlaceholder(t *testing.T) {
	testCases := []struct {
		name     string
		template string
		input    map[string]any
		want     string
	}{
		{
			name:     "valid placeholders still render",
			template: "hello {{name}}!",
			input:    map[string]any{"name": "world"},
			want:     "hello world!",
		},
		{
			name:     "valid indexed path still renders",
			template: "{{user.profile[0].name}}",
			input:    map[string]any{"user": map[string]any{"profile": []any{map[string]any{"name": "alice"}}}},
			want:     "alice",
		},
		{
			name:     "unclosed bracket is kept as literal",
			template: "prefix {{user[}} suffix",
			input:    map[string]any{"user": []any{"a"}},
			want:     "prefix {{user[}} suffix",
		},
		{
			name:     "non-numeric index is kept as literal",
			template: "prefix {{user[abc]}} suffix",
			input:    map[string]any{"user": []any{"a"}},
			want:     "prefix {{user[abc]}} suffix",
		},
		{
			name:     "trailing garbage after index is kept as literal",
			template: "prefix {{user[0]x}} suffix",
			input:    map[string]any{"user": []any{"a"}},
			want:     "prefix {{user[0]x}} suffix",
		},
		{
			name:     "malformed placeholder does not duplicate adjacent text",
			template: "a{{user[}}b {{name}}",
			input:    map[string]any{"user": []any{"a"}, "name": "world"},
			want:     "a{{user[}}b world",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Render(context.Background(), tc.template, tc.input, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
