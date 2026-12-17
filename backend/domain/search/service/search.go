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

	model "github.com/coze-dev/coze-studio/backend/crossdomain/search/model"
	searchEntity "github.com/coze-dev/coze-studio/backend/domain/search/entity"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/conv"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
)

type searchImpl struct{}

// NewDomainService creates the search domain service. Project and resource
// search are served directly by PostgreSQL wide tables (project_draft /
// coze_resource) with pg_trgm indexes.
func NewDomainService(ctx context.Context) Search {
	return &searchImpl{}
}

func formatProjectNextCursor(ob string, val *searchEntity.ProjectDocument) string {
	fieldName2Cursor := map[string]string{
		model.FieldOfCreateTime:       conv.Int64ToStr(val.GetCreateTime()),
		model.FieldOfUpdateTime:       conv.Int64ToStr(val.GetUpdateTime()),
		model.FieldOfPublishTime:      conv.Int64ToStr(val.GetPublishTime()),
		model.FieldOfFavTime:          conv.Int64ToStr(val.GetFavTime()),
		model.FieldOfRecentlyOpenTime: conv.Int64ToStr(val.GetRecentlyOpenTime()),
	}

	res, ok := fieldName2Cursor[ob]
	if !ok {
		return ""
	}

	return res
}

func formatResourceNextCursor(ob string, val *searchEntity.ResourceDocument) string {
	fieldName2Cursor := map[string]string{
		model.FieldOfCreateTime:  conv.Int64ToStr(val.GetCreateTime()),
		model.FieldOfUpdateTime:  conv.Int64ToStr(val.GetUpdateTime()),
		model.FieldOfPublishTime: conv.Int64ToStr(val.GetPublishTime()),
	}

	res, ok := fieldName2Cursor[ob]
	if !ok {
		return ""
	}

	return res
}

func (s *searchImpl) SearchProjects(ctx context.Context, req *searchEntity.SearchProjectsRequest) (resp *searchEntity.SearchProjectsResponse, err error) {
	logs.CtxDebugf(ctx, "[SearchProjects] search : %s", conv.DebugJsonToStr(req))
	return s.searchProjectsPG(ctx, req)
}

func (s *searchImpl) SearchResources(ctx context.Context, req *searchEntity.SearchResourcesRequest) (resp *searchEntity.SearchResourcesResponse, err error) {
	logs.CtxDebugf(ctx, "[SearchResources] search : %s", conv.DebugJsonToStr(req))
	return s.searchResourcesPG(ctx, req)
}
