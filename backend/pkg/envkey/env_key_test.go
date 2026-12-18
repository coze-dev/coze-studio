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

package envkey

import (
	"math"
	"strconv"
	"testing"
)

func TestGetI64D(t *testing.T) {
	t.Run("parses values above int32 range", func(t *testing.T) {
		const key = "COZE_TEST_ENVKEY_I64D_LARGE"
		large := int64(math.MaxInt32) + 12345
		t.Setenv(key, strconv.FormatInt(large, 10))
		if got := GetI64D(key, 42); got != large {
			t.Fatalf("GetI64D() = %d, want %d", got, large)
		}
	})

	t.Run("parses negative values below int32 range", func(t *testing.T) {
		const key = "COZE_TEST_ENVKEY_I64D_NEG"
		small := int64(math.MinInt32) - 12345
		t.Setenv(key, strconv.FormatInt(small, 10))
		if got := GetI64D(key, 42); got != small {
			t.Fatalf("GetI64D() = %d, want %d", got, small)
		}
	})

	t.Run("falls back to default on unset or invalid values", func(t *testing.T) {
		const key = "COZE_TEST_ENVKEY_I64D_INVALID"
		t.Setenv(key, "not-an-int")
		if got := GetI64D(key, 99); got != 99 {
			t.Fatalf("GetI64D() = %d, want 99", got)
		}
		if got := GetI64D("COZE_TEST_ENVKEY_I64D_UNSET", 77); got != 77 {
			t.Fatalf("GetI64D() = %d, want 77", got)
		}
	})
}
