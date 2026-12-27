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

package knowledge

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity/vo"
)

func newKnowledgeIndexerNode(overlap float64, maxToken int64) *vo.Node {
	n := &vo.Node{
		ID: "191672",
		Data: &vo.Data{
			Meta: &vo.NodeMetaFE{Title: "knowledge write"},
			Inputs: &vo.Inputs{
				Knowledge: &vo.Knowledge{
					DatasetParam: []*vo.Param{
						{
							Name: "datasetList",
							Input: &vo.BlockInput{
								Value: &vo.BlockInputValue{
									Type:    vo.BlockInputValueTypeLiteral,
									Content: []any{"7480093452068470793"},
								},
							},
						},
					},
				},
			},
		},
	}
	n.Data.Inputs.StrategyParam.ParsingStrategy.ParsingType = "accurate"
	n.Data.Inputs.StrategyParam.ChunkStrategy.ChunkType = "custom"
	n.Data.Inputs.StrategyParam.ChunkStrategy.MaxToken = maxToken
	n.Data.Inputs.StrategyParam.ChunkStrategy.Overlap = overlap
	return n
}

func TestIndexerConfigAdaptOverlapIsPercentage(t *testing.T) {
	tests := []struct {
		name     string
		overlap  float64
		maxToken int64
		want     int64
	}{
		{name: "default ratio", overlap: 0.1, maxToken: 800, want: 10},
		{name: "max ratio", overlap: 0.9, maxToken: 800, want: 90},
		{name: "rounds floating point ratio", overlap: 0.29, maxToken: 800, want: 29},
		{name: "zero ratio", overlap: 0, maxToken: 800, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns, err := (&IndexerConfig{}).Adapt(context.Background(), newKnowledgeIndexerNode(tt.overlap, tt.maxToken))
			assert.NoError(t, err)

			cfg, ok := ns.Configs.(*IndexerConfig)
			assert.True(t, ok)
			assert.Equal(t, tt.want, cfg.ChunkingStrategy.Overlap)
		})
	}
}

func TestIndexerConfigAdaptRejectsInvalidOverlapRatio(t *testing.T) {
	tests := []struct {
		name    string
		overlap float64
	}{
		{name: "negative ratio", overlap: -0.1},
		{name: "full ratio", overlap: 1.0},
		{name: "ratio rounding to full overlap", overlap: 0.995},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&IndexerConfig{}).Adapt(context.Background(), newKnowledgeIndexerNode(tt.overlap, 800))
			assert.Error(t, err)
		})
	}
}
