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

package workflow

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	apiworkflow "github.com/coze-dev/coze-studio/backend/api/model/workflow"
	"github.com/coze-dev/coze-studio/backend/crossdomain/user"
	workflowModel "github.com/coze-dev/coze-studio/backend/crossdomain/workflow/model"
	userentity "github.com/coze-dev/coze-studio/backend/domain/user/entity"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity/vo"
	mockCrossUser "github.com/coze-dev/coze-studio/backend/internal/mock/crossdomain/crossuser"
	mockWorkflow "github.com/coze-dev/coze-studio/backend/internal/mock/domain/workflow"
	"github.com/coze-dev/coze-studio/backend/pkg/ctxcache"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
	"github.com/coze-dev/coze-studio/backend/types/consts"
)

func setupWorkflowScopeTest(t *testing.T, spaceID, userID int64) (context.Context, *mockWorkflow.MockService) {
	t.Helper()

	ctrl := gomock.NewController(t)
	oldUserSVC := user.DefaultSVC()
	oldSVC := SVC
	t.Cleanup(func() {
		user.SetDefaultSVC(oldUserSVC)
		SVC = oldSVC
	})

	mockUser := mockCrossUser.NewMockUser(ctrl)
	mockUser.EXPECT().GetUserSpaceList(gomock.Any(), userID).Return(
		[]*user.EntitySpace{{ID: spaceID}}, nil,
	)
	user.SetDefaultSVC(mockUser)

	domainSVC := mockWorkflow.NewMockService(ctrl)
	SVC = &ApplicationService{DomainSVC: domainSVC}

	ctx := ctxcache.Init(context.Background())
	ctxcache.Store(ctx, consts.SessionDataKeyInCtx, &userentity.Session{UserID: userID})
	return ctx, domainSVC
}

func TestGetWorkflowDetailScopesQueryToRequestSpace(t *testing.T) {
	const (
		spaceID    = int64(1001)
		userID     = int64(42)
		workflowID = int64(9001)
	)

	ctx, domainSVC := setupWorkflowScopeTest(t, spaceID, userID)

	domainSVC.EXPECT().MGet(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, policy *vo.MGetPolicy) ([]*entity.Workflow, int64, error) {
			require.NotNil(t, policy.MetaQuery.SpaceID)
			assert.Equal(t, spaceID, *policy.MetaQuery.SpaceID)
			assert.Equal(t, []int64{workflowID}, policy.MetaQuery.IDs)
			assert.Equal(t, workflowModel.FromDraft, policy.QType)
			return nil, 0, nil
		},
	)

	resp, err := SVC.GetWorkflowDetail(ctx, &apiworkflow.GetWorkflowDetailRequest{
		SpaceID:     ptr.Of(strconv.FormatInt(spaceID, 10)),
		WorkflowIds: []string{strconv.FormatInt(workflowID, 10)},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Empty(t, resp.List)
}

func TestGetWorkflowDetailInfoScopesQueriesToRequestSpace(t *testing.T) {
	const (
		spaceID        = int64(1001)
		userID         = int64(42)
		draftID        = int64(9001)
		versionedID    = int64(9002)
		workflowVerStr = "v1.0.0"
	)

	ctx, domainSVC := setupWorkflowScopeTest(t, spaceID, userID)

	policies := make(map[workflowModel.Locator]*vo.MGetPolicy)
	domainSVC.EXPECT().MGet(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(
		func(_ context.Context, policy *vo.MGetPolicy) ([]*entity.Workflow, int64, error) {
			policies[policy.QType] = policy
			return nil, 0, nil
		},
	)

	resp, err := SVC.GetWorkflowDetailInfo(ctx, &apiworkflow.GetWorkflowDetailInfoRequest{
		SpaceID: ptr.Of(strconv.FormatInt(spaceID, 10)),
		WorkflowFilterList: []*apiworkflow.WorkflowFilter{
			{WorkflowID: strconv.FormatInt(draftID, 10)},
			{WorkflowID: strconv.FormatInt(versionedID, 10), WorkflowVersion: ptr.Of(workflowVerStr)},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	for _, qType := range []workflowModel.Locator{
		workflowModel.FromDraft,
		workflowModel.FromSpecificVersion,
	} {
		policy, ok := policies[qType]
		require.True(t, ok, "missing MGet call for qType %v", qType)
		require.NotNil(t, policy.MetaQuery.SpaceID)
		assert.Equal(t, spaceID, *policy.MetaQuery.SpaceID)
	}
	assert.Equal(t, []int64{draftID}, policies[workflowModel.FromDraft].MetaQuery.IDs)
	assert.Equal(t, []int64{versionedID}, policies[workflowModel.FromSpecificVersion].MetaQuery.IDs)
}

func TestGetLLMNodeFCSettingDetailScopesQueriesToRequestSpace(t *testing.T) {
	const (
		spaceID     = int64(1001)
		userID      = int64(42)
		workflowID  = int64(9001)
		versionedID = int64(9002)
	)

	ctx, domainSVC := setupWorkflowScopeTest(t, spaceID, userID)

	policies := make(map[workflowModel.Locator]*vo.MGetPolicy)
	domainSVC.EXPECT().MGet(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(
		func(_ context.Context, policy *vo.MGetPolicy) ([]*entity.Workflow, int64, error) {
			policies[policy.QType] = policy
			return nil, 0, nil
		},
	)

	resp, err := SVC.GetLLMNodeFCSettingDetail(ctx, &apiworkflow.GetLLMNodeFCSettingDetailRequest{
		WorkflowID: strconv.FormatInt(workflowID, 10),
		SpaceID:    strconv.FormatInt(spaceID, 10),
		WorkflowList: []*apiworkflow.WorkflowFCItem{
			{WorkflowID: strconv.FormatInt(workflowID, 10)},
			{WorkflowID: strconv.FormatInt(versionedID, 10), WorkflowVersion: ptr.Of("v1.0.0")},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	for _, qType := range []workflowModel.Locator{
		workflowModel.FromDraft,
		workflowModel.FromSpecificVersion,
	} {
		policy, ok := policies[qType]
		require.True(t, ok, "missing MGet call for qType %v", qType)
		require.NotNil(t, policy.MetaQuery.SpaceID)
		assert.Equal(t, spaceID, *policy.MetaQuery.SpaceID)
	}
}
