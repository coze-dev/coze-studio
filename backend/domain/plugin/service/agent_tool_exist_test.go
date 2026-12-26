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

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/coze-dev/coze-studio/backend/domain/plugin/dto"
	"github.com/coze-dev/coze-studio/backend/domain/plugin/entity"
	"github.com/coze-dev/coze-studio/backend/domain/plugin/repository"
)

type onlinePluginRepoStub struct {
	repository.PluginRepository
}

func (s *onlinePluginRepoStub) GetOnlinePlugin(_ context.Context, _ int64, _ ...repository.PluginSelectedOptions) (*entity.PluginInfo, bool, error) {
	return nil, true, nil
}

type missingOnlineToolRepoStub struct {
	repository.ToolRepository
}

func (s *missingOnlineToolRepoStub) GetDraftAgentToolWithToolName(_ context.Context, _ int64, _ string) (*entity.ToolInfo, bool, error) {
	return &entity.ToolInfo{ID: 11}, true, nil
}

func (s *missingOnlineToolRepoStub) GetOnlineTool(_ context.Context, _ int64) (*entity.ToolInfo, bool, error) {
	return nil, false, nil
}

func TestGetDraftAgentToolByNameReturnsNotFoundWhenOnlineToolIsMissing(t *testing.T) {
	svc := &pluginServiceImpl{
		pluginRepo: &onlinePluginRepoStub{},
		toolRepo:   &missingOnlineToolRepoStub{},
	}

	tool, err := svc.GetDraftAgentToolByName(context.Background(), 7, 99, "search")
	assert.Nil(t, tool)
	assert.Error(t, err)
}

func TestUpdateBotDefaultParamsReturnsNotFoundWhenOnlineToolIsMissing(t *testing.T) {
	svc := &pluginServiceImpl{
		pluginRepo: &onlinePluginRepoStub{},
		toolRepo:   &missingOnlineToolRepoStub{},
	}

	err := svc.UpdateBotDefaultParams(context.Background(), &dto.UpdateBotDefaultParamsRequest{
		PluginID: 99,
		AgentID:  7,
		ToolName: "search",
	})
	assert.Error(t, err)
}
