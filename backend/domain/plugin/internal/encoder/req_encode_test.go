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

package encoder

import (
	"encoding/json"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
)

func integerSchemaRef() *openapi3.SchemaRef {
	return &openapi3.SchemaRef{
		Value: &openapi3.Schema{
			Type: openapi3.TypeInteger,
		},
	}
}

func TestTryCorrectInt64(t *testing.T) {
	t.Run("valid string", func(t *testing.T) {
		got, err := tryCorrectInt64("42")
		assert.NoError(t, err)
		assert.Equal(t, int64(42), got)
	})

	t.Run("valid json number", func(t *testing.T) {
		got, err := tryCorrectInt64(json.Number("42"))
		assert.NoError(t, err)
		assert.Equal(t, int64(42), got)
	})

	t.Run("invalid string", func(t *testing.T) {
		got, err := tryCorrectInt64("not-a-number")
		assert.Error(t, err)
		assert.Zero(t, got)
	})

	t.Run("invalid json number", func(t *testing.T) {
		got, err := tryCorrectInt64(json.Number("1.5x"))
		assert.Error(t, err)
		assert.Zero(t, got)
	})

	t.Run("overflowing string", func(t *testing.T) {
		got, err := tryCorrectInt64("99999999999999999999999999")
		assert.Error(t, err)
		assert.Zero(t, got)
	})
}

func TestTryCorrectValueTypeIntegerPropagatesParseError(t *testing.T) {
	got, err := TryCorrectValueType("age", integerSchemaRef(), "not-a-number")
	assert.Error(t, err)
	assert.Equal(t, int64(0), got)
}

func TestTryCorrectValueTypeNestedIntegerPropagatesParseError(t *testing.T) {
	schemaRef := &openapi3.SchemaRef{
		Value: &openapi3.Schema{
			Type: openapi3.TypeArray,
			Items: &openapi3.SchemaRef{
				Value: &openapi3.Schema{
					Type: openapi3.TypeInteger,
				},
			},
		},
	}

	got, err := TryCorrectValueType("ids", schemaRef, []any{"1", "not-a-number"})
	assert.Error(t, err)
	assert.Nil(t, got)
}
