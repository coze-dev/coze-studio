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

package validate

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity/vo"
	varmock "github.com/coze-dev/coze-studio/backend/domain/workflow/variable/varmock"
)

func newVariableAssignerValidator(getter *varmock.MockVariablesMetaGetter, appID, agentID *int64) *CanvasValidator {
	return &CanvasValidator{
		cfg: &Config{
			Canvas: &vo.Canvas{
				Nodes: []*vo.Node{
					{
						ID:   "node-1",
						Type: entity.NodeTypeVariableAssigner.IDStr(),
						Data: &vo.Data{
							Meta: &vo.NodeMetaFE{Title: "assigner"},
							Inputs: &vo.Inputs{
								InputParameters: []*vo.Param{
									{
										Name: "x",
										Left: &vo.BlockInput{Type: vo.VariableTypeString},
									},
								},
							},
						},
					},
				},
			},
			AppID:               appID,
			AgentID:             agentID,
			VariablesMetaGetter: getter,
		},
	}
}

func TestCheckGlobalVariablesReturnsMetaGetterError(t *testing.T) {
	ctx := context.Background()

	t.Run("app variables meta error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		appID := int64(123)
		getter := varmock.NewMockVariablesMetaGetter(ctrl)
		wantErr := errors.New("get app variables meta failed")
		getter.EXPECT().GetAppVariablesMeta(ctx, "123", "").Return(nil, wantErr)

		validator := newVariableAssignerValidator(getter, &appID, nil)
		issues, err := validator.CheckGlobalVariables(ctx)

		assert.Nil(t, issues)
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("agent variables meta error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		agentID := int64(456)
		getter := varmock.NewMockVariablesMetaGetter(ctrl)
		wantErr := errors.New("get agent variables meta failed")
		getter.EXPECT().GetAgentVariablesMeta(ctx, agentID, "").Return(nil, wantErr)

		validator := newVariableAssignerValidator(getter, nil, &agentID)
		issues, err := validator.CheckGlobalVariables(ctx)

		assert.Nil(t, issues)
		assert.ErrorIs(t, err, wantErr)
	})
}

func TestCheckGlobalVariablesDetectsTypeMismatch(t *testing.T) {
	ctx := context.Background()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	appID := int64(123)
	getter := varmock.NewMockVariablesMetaGetter(ctrl)
	getter.EXPECT().GetAppVariablesMeta(ctx, "123", "").Return(map[string]*vo.TypeInfo{
		"x": {Type: vo.DataTypeInteger},
	}, nil)

	validator := newVariableAssignerValidator(getter, &appID, nil)
	issues, err := validator.CheckGlobalVariables(ctx)

	assert.NoError(t, err)
	assert.Len(t, issues, 1)
	assert.Equal(t, "node-1", issues[0].NodeErr.NodeID)
	assert.Contains(t, issues[0].Message, "type mismatch")
}
