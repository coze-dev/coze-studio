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

import "testing"

func TestTokenizeQuery(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"小猫最喜欢吃什么食物？", []string{"小猫", "猫最", "最喜", "喜欢", "欢吃", "吃什", "么食", "食物"}},
		{"What is the capital of France?", []string{"capital", "france"}},
		{"员工手册 考勤制度", []string{"员工", "工手", "手册", "考勤", "勤制", "制度"}},
	}
	for _, c := range cases {
		got := tokenizeQuery(c.in)
		t.Logf("%q -> %v", c.in, got)
		if len(got) == 0 {
			t.Fatalf("empty tokens for %q", c.in)
		}
	}
	if got := tokenizeQuery("请问"); len(got) != 0 {
		t.Fatalf("stop words should be removed, got %v", got)
	}
}
