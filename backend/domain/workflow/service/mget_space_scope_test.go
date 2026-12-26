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
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	workflowModel "github.com/coze-dev/coze-studio/backend/crossdomain/workflow/model"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity/vo"
	mockWorkflow "github.com/coze-dev/coze-studio/backend/internal/mock/domain/workflow"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

func TestMGetSpecificVersionSkipsWorkflowsFilteredOutByMetaQuery(t *testing.T) {
	const (
		spaceID   = int64(1001)
		visibleID = int64(9001)
		hiddenID  = int64(9002)
		version   = "v1.0.0"
	)

	ctrl := gomock.NewController(t)
	repo := mockWorkflow.NewMockRepository(ctrl)

	repo.EXPECT().MGetMetas(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, query *vo.MetaQuery) (map[int64]*vo.Meta, int64, error) {
			require.NotNil(t, query.SpaceID)
			assert.Equal(t, spaceID, *query.SpaceID)
			return map[int64]*vo.Meta{
				visibleID: {SpaceID: spaceID},
			}, 1, nil
		},
	)
	// The hidden workflow must not be loaded from the version table at all.
	repo.EXPECT().GetVersion(gomock.Any(), visibleID, version).Return(&vo.VersionInfo{
		VersionMeta: &vo.VersionMeta{Version: version},
		CanvasInfo:  vo.CanvasInfo{Canvas: "{}"},
	}, true, nil)

	svc := NewWorkflowService(repo)
	wfs, total, err := svc.MGet(context.Background(), &vo.MGetPolicy{
		MetaQuery: vo.MetaQuery{
			IDs:     []int64{visibleID, hiddenID},
			SpaceID: ptr.Of(spaceID),
		},
		QType: workflowModel.FromSpecificVersion,
		Versions: map[int64]string{
			visibleID: version,
			hiddenID:  version,
		},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, wfs, 1)
	assert.Equal(t, visibleID, wfs[0].ID)
	require.NotNil(t, wfs[0].Meta)
	assert.Equal(t, spaceID, wfs[0].Meta.SpaceID)
}
