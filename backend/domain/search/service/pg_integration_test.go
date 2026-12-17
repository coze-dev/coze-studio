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
	"os"
	"testing"

	"github.com/bytedance/sonic"
	"gorm.io/gorm"

	appcommon "github.com/coze-dev/coze-studio/backend/api/model/app/intelligence/common"
	resourcecommon "github.com/coze-dev/coze-studio/backend/api/model/resource/common"
	"github.com/coze-dev/coze-studio/backend/domain/search/entity"
	searchstorepgvector "github.com/coze-dev/coze-studio/backend/infra/document/searchstore/impl/pgvector"
	"github.com/coze-dev/coze-studio/backend/infra/eventbus"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

const (
	pgSearchProjectSpaceID  = int64(990001)
	pgSearchResourceSpaceID = int64(990002)
	pgSearchResourceAppID   = int64(990003)
)

func openSearchServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := ormpostgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	searchstorepgvector.SetDefaultDB(db)
	cleanup := func() {
		db.Exec("DELETE FROM project_draft WHERE space_id IN (?, ?)", pgSearchProjectSpaceID, pgSearchResourceSpaceID)
		db.Exec("DELETE FROM coze_resource WHERE space_id IN (?, ?, ?)", pgSearchResourceSpaceID, pgSearchResourceAppID, pgSearchProjectSpaceID)
	}
	cleanup()
	t.Cleanup(cleanup)
	return db
}

func sendProjectEvent(t *testing.T, ctx context.Context, op entity.OpType, doc *entity.ProjectDocument) {
	t.Helper()
	h := NewProjectHandler(ctx)
	body, err := sonic.Marshal(&entity.ProjectDomainEvent{OpType: op, Project: doc})
	if err != nil {
		t.Fatalf("marshal project event: %v", err)
	}
	if err := h.HandleMessage(ctx, &eventbus.Message{Body: body}); err != nil {
		t.Fatalf("handle project event: %v", err)
	}
}

func sendResourceEvent(t *testing.T, ctx context.Context, op entity.OpType, doc *entity.ResourceDocument) {
	t.Helper()
	h := NewResourceHandler(ctx)
	body, err := sonic.Marshal(&entity.ResourceDomainEvent{OpType: op, Resource: doc})
	if err != nil {
		t.Fatalf("marshal resource event: %v", err)
	}
	if err := h.HandleMessage(ctx, &eventbus.Message{Body: body}); err != nil {
		t.Fatalf("handle resource event: %v", err)
	}
}

func projectIDs(docs []*entity.ProjectDocument) []int64 {
	out := make([]int64, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.ID)
	}
	return out
}

func resourceIDs(docs []*entity.ResourceDocument) []int64 {
	out := make([]int64, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.ResID)
	}
	return out
}

func equalIDs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestPostgresSearchProjects(t *testing.T) {
	openSearchServiceTestDB(t)
	t.Setenv("SEARCH_TYPE", "postgres")
	ctx := context.Background()
	svc := NewDomainService(ctx)

	projects := []*entity.ProjectDocument{
		{ID: 1001, Type: appcommon.IntelligenceType(1), Status: appcommon.IntelligenceStatus(1), Name: ptr.Of("智能客服助手"), SpaceID: ptr.Of(pgSearchProjectSpaceID), OwnerID: ptr.Of(int64(7)), HasPublished: ptr.Of(1), CreateTimeMS: ptr.Of(int64(100)), UpdateTimeMS: ptr.Of(int64(1000)), PublishTimeMS: ptr.Of(int64(900)), IsFav: ptr.Of(0), IsRecentlyOpen: ptr.Of(0), FavTimeMS: ptr.Of(int64(0)), RecentlyOpenMS: ptr.Of(int64(0))},
		{ID: 1002, Type: appcommon.IntelligenceType(2), Status: appcommon.IntelligenceStatus(1), Name: ptr.Of("智能工作流"), SpaceID: ptr.Of(pgSearchProjectSpaceID), OwnerID: ptr.Of(int64(8)), HasPublished: ptr.Of(0), CreateTimeMS: ptr.Of(int64(200)), UpdateTimeMS: ptr.Of(int64(2000)), PublishTimeMS: ptr.Of(int64(0)), IsFav: ptr.Of(1), IsRecentlyOpen: ptr.Of(0), FavTimeMS: ptr.Of(int64(2100)), RecentlyOpenMS: ptr.Of(int64(0))},
		{ID: 1003, Type: appcommon.IntelligenceType(1), Status: appcommon.IntelligenceStatus(2), Name: ptr.Of("数据分析机器人"), SpaceID: ptr.Of(pgSearchProjectSpaceID), OwnerID: ptr.Of(int64(7)), HasPublished: ptr.Of(1), CreateTimeMS: ptr.Of(int64(300)), UpdateTimeMS: ptr.Of(int64(3000)), PublishTimeMS: ptr.Of(int64(2900)), IsFav: ptr.Of(0), IsRecentlyOpen: ptr.Of(1), FavTimeMS: ptr.Of(int64(0)), RecentlyOpenMS: ptr.Of(int64(3200))},
		{ID: 1004, Type: appcommon.IntelligenceType(2), Status: appcommon.IntelligenceStatus(1), Name: ptr.Of("数据报表工具"), SpaceID: ptr.Of(pgSearchProjectSpaceID), OwnerID: ptr.Of(int64(9)), HasPublished: ptr.Of(0), CreateTimeMS: ptr.Of(int64(400)), UpdateTimeMS: ptr.Of(int64(4000)), PublishTimeMS: ptr.Of(int64(0)), IsFav: ptr.Of(0), IsRecentlyOpen: ptr.Of(0), FavTimeMS: ptr.Of(int64(0)), RecentlyOpenMS: ptr.Of(int64(0))},
	}
	for _, p := range projects {
		sendProjectEvent(t, ctx, entity.Created, p)
	}

	// default order: update_time desc
	resp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Limit: 2})
	if err != nil {
		t.Fatalf("SearchProjects: %v", err)
	}
	if !equalIDs(projectIDs(resp.Data), []int64{1004, 1003}) {
		t.Fatalf("unexpected first page: %v", projectIDs(resp.Data))
	}
	if !resp.HasMore || resp.NextCursor != "3000" {
		t.Fatalf("unexpected paging meta: hasMore=%v cursor=%s", resp.HasMore, resp.NextCursor)
	}

	// next page via cursor
	resp2, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Limit: 2, Cursor: resp.NextCursor})
	if err != nil {
		t.Fatalf("SearchProjects page2: %v", err)
	}
	if !equalIDs(projectIDs(resp2.Data), []int64{1002, 1001}) {
		t.Fatalf("unexpected second page: %v", projectIDs(resp2.Data))
	}
	if resp2.HasMore {
		t.Fatalf("second page should not have more")
	}
	if resp2.Data[0].GetName() != "智能工作流" || !resp2.Data[0].GetIsFav() || resp2.Data[0].GetFavTime() != 2100 {
		t.Fatalf("unexpected project doc: %+v", resp2.Data[0])
	}

	// asc order + publish time ordering
	respAsc, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, OrderFiledName: "publish_time", OrderAsc: true, Limit: 10})
	if err != nil {
		t.Fatalf("SearchProjects asc: %v", err)
	}
	for i := 1; i < len(respAsc.Data); i++ {
		if respAsc.Data[i-1].GetPublishTime() > respAsc.Data[i].GetPublishTime() {
			t.Fatalf("not sorted asc: %v", respAsc.Data)
		}
	}

	// Chinese fuzzy name
	nameResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Name: "智能", Limit: 10})
	if err != nil {
		t.Fatalf("SearchProjects name: %v", err)
	}
	if !equalIDs(projectIDs(nameResp.Data), []int64{1002, 1001}) {
		t.Fatalf("unexpected name search result: %v", projectIDs(nameResp.Data))
	}

	// exact project id
	byID, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: 0, ProjectID: 1003, Limit: 10})
	if err != nil || len(byID.Data) != 1 || byID.Data[0].ID != 1003 {
		t.Fatalf("unexpected project by id: %v err=%v", byID, err)
	}

	// filters: owner, published, fav, status/types
	ownerResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, OwnerID: 7, Limit: 10})
	if err != nil || !equalIDs(projectIDs(ownerResp.Data), []int64{1003, 1001}) {
		t.Fatalf("unexpected owner filter: %v err=%v", projectIDs(ownerResp.Data), err)
	}
	pubResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, IsPublished: true, Limit: 10})
	if err != nil || !equalIDs(projectIDs(pubResp.Data), []int64{1003, 1001}) {
		t.Fatalf("unexpected published filter: %v err=%v", projectIDs(pubResp.Data), err)
	}
	favResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, IsFav: true, Limit: 10})
	if err != nil || !equalIDs(projectIDs(favResp.Data), []int64{1002}) {
		t.Fatalf("unexpected fav filter: %v err=%v", projectIDs(favResp.Data), err)
	}
	recentResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, IsRecentlyOpen: true, Limit: 10})
	if err != nil || !equalIDs(projectIDs(recentResp.Data), []int64{1003}) {
		t.Fatalf("unexpected recently open filter: %v err=%v", projectIDs(recentResp.Data), err)
	}
	statusResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Status: []appcommon.IntelligenceStatus{2}, Limit: 10})
	if err != nil || !equalIDs(projectIDs(statusResp.Data), []int64{1003}) {
		t.Fatalf("unexpected status filter: %v err=%v", projectIDs(statusResp.Data), err)
	}
	typeResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Types: []appcommon.IntelligenceType{2}, Limit: 10})
	if err != nil || !equalIDs(projectIDs(typeResp.Data), []int64{1004, 1002}) {
		t.Fatalf("unexpected types filter: %v err=%v", projectIDs(typeResp.Data), err)
	}

	// update (upsert) then delete
	updated := *projects[3]
	updated.Name = ptr.Of("已重命名的工作流")
	updated.UpdateTimeMS = ptr.Of(int64(5000))
	sendProjectEvent(t, ctx, entity.Updated, &updated)
	upResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Name: "已重命名", Limit: 10})
	if err != nil || !equalIDs(projectIDs(upResp.Data), []int64{1004}) || upResp.Data[0].UpdateTimeMS == nil || *upResp.Data[0].UpdateTimeMS != 5000 {
		t.Fatalf("unexpected updated project: %v err=%v", upResp, err)
	}

	sendProjectEvent(t, ctx, entity.Deleted, &entity.ProjectDocument{ID: 1002})
	delResp, err := svc.SearchProjects(ctx, &entity.SearchProjectsRequest{SpaceID: pgSearchProjectSpaceID, Limit: 10})
	if err != nil || !equalIDs(projectIDs(delResp.Data), []int64{1004, 1003, 1001}) {
		t.Fatalf("unexpected after delete: %v err=%v", projectIDs(delResp.Data), err)
	}
}

func TestPostgresSearchResources(t *testing.T) {
	openSearchServiceTestDB(t)
	t.Setenv("SEARCH_TYPE", "postgres")
	ctx := context.Background()
	svc := NewDomainService(ctx)

	resources := []*entity.ResourceDocument{
		{ResID: 2001, ResType: resourcecommon.ResType(1), ResSubType: ptr.Of(int32(1)), Name: ptr.Of("智能体甲"), OwnerID: ptr.Of(int64(7)), SpaceID: ptr.Of(pgSearchResourceSpaceID), APPID: ptr.Of(int64(0)), BizStatus: ptr.Of(int64(1)), PublishStatus: ptr.Of(resourcecommon.PublishStatus(1)), CreateTimeMS: ptr.Of(int64(100)), UpdateTimeMS: ptr.Of(int64(1000)), PublishTimeMS: ptr.Of(int64(900))},
		{ResID: 2002, ResType: resourcecommon.ResType(1), ResSubType: ptr.Of(int32(2)), Name: ptr.Of("智能体乙"), OwnerID: ptr.Of(int64(8)), SpaceID: ptr.Of(pgSearchResourceSpaceID), APPID: ptr.Of(int64(0)), BizStatus: ptr.Of(int64(1)), PublishStatus: ptr.Of(resourcecommon.PublishStatus(1)), CreateTimeMS: ptr.Of(int64(200)), UpdateTimeMS: ptr.Of(int64(2000)), PublishTimeMS: ptr.Of(int64(1900))},
		{ResID: 2003, ResType: resourcecommon.ResType(2), ResSubType: ptr.Of(int32(1)), Name: ptr.Of("工作流丙"), OwnerID: ptr.Of(int64(7)), SpaceID: ptr.Of(pgSearchResourceSpaceID), APPID: ptr.Of(int64(0)), BizStatus: ptr.Of(int64(2)), PublishStatus: ptr.Of(resourcecommon.PublishStatus(2)), CreateTimeMS: ptr.Of(int64(300)), UpdateTimeMS: ptr.Of(int64(3000)), PublishTimeMS: ptr.Of(int64(0))},
		{ResID: 2004, ResType: resourcecommon.ResType(2), ResSubType: ptr.Of(int32(2)), Name: ptr.Of("知识库丁"), OwnerID: ptr.Of(int64(9)), SpaceID: ptr.Of(pgSearchResourceSpaceID), APPID: ptr.Of(int64(0)), BizStatus: ptr.Of(int64(2)), PublishStatus: ptr.Of(resourcecommon.PublishStatus(1)), CreateTimeMS: ptr.Of(int64(400)), UpdateTimeMS: ptr.Of(int64(4000)), PublishTimeMS: ptr.Of(int64(3900))},
		// resource under an app (should be excluded from space-level search)
		{ResID: 2005, ResType: resourcecommon.ResType(1), ResSubType: ptr.Of(int32(1)), Name: ptr.Of("应用内资源"), OwnerID: ptr.Of(int64(7)), SpaceID: ptr.Of(pgSearchResourceSpaceID), APPID: ptr.Of(pgSearchResourceAppID), BizStatus: ptr.Of(int64(1)), PublishStatus: ptr.Of(resourcecommon.PublishStatus(1)), CreateTimeMS: ptr.Of(int64(500)), UpdateTimeMS: ptr.Of(int64(5000)), PublishTimeMS: ptr.Of(int64(4900))},
	}
	for _, r := range resources {
		sendResourceEvent(t, ctx, entity.Created, r)
	}

	// space-level search excludes rows bound to an app
	resp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Limit: 2})
	if err != nil {
		t.Fatalf("SearchResources: %v", err)
	}
	if !equalIDs(resourceIDs(resp.Data), []int64{2004, 2003}) {
		t.Fatalf("unexpected resource first page: %v", resourceIDs(resp.Data))
	}
	if !resp.HasMore || resp.TotalHits == nil || *resp.TotalHits != 4 || resp.NextCursor != "3000" {
		t.Fatalf("unexpected resource meta: hasMore=%v total=%v cursor=%s", resp.HasMore, resp.TotalHits, resp.NextCursor)
	}
	if resp.Data[0].GetResSubType() != 2 || resp.Data[0].PublishStatus == nil || *resp.Data[0].PublishStatus != 1 {
		t.Fatalf("unexpected resource doc: %+v", resp.Data[0])
	}

	// cursor next page
	resp2, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Limit: 2, Cursor: resp.NextCursor})
	if err != nil || !equalIDs(resourceIDs(resp2.Data), []int64{2002, 2001}) || resp2.HasMore {
		t.Fatalf("unexpected resource second page: %v err=%v", resourceIDs(resp2.Data), err)
	}

	// page based pagination
	page := int32(2)
	respPage, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Limit: 2, Page: &page})
	if err != nil || !equalIDs(resourceIDs(respPage.Data), []int64{2002, 2001}) {
		t.Fatalf("unexpected resource page 2: %v err=%v", resourceIDs(respPage.Data), err)
	}

	// app-level search
	appResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{APPID: pgSearchResourceAppID, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(appResp.Data), []int64{2005}) {
		t.Fatalf("unexpected app resources: %v err=%v", resourceIDs(appResp.Data), err)
	}

	// Chinese fuzzy name
	nameResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Name: "智能体", Limit: 10})
	if err != nil || !equalIDs(resourceIDs(nameResp.Data), []int64{2002, 2001}) {
		t.Fatalf("unexpected resource name search: %v err=%v", resourceIDs(nameResp.Data), err)
	}

	// owner filter
	ownerResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, OwnerID: 7, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(ownerResp.Data), []int64{2003, 2001}) {
		t.Fatalf("unexpected resource owner filter: %v err=%v", resourceIDs(ownerResp.Data), err)
	}

	// res type filter (single)
	typeResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, ResTypeFilter: []resourcecommon.ResType{1}, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(typeResp.Data), []int64{2002, 2001}) {
		t.Fatalf("unexpected resource type filter: %v err=%v", resourceIDs(typeResp.Data), err)
	}
	// res type + sub type filter
	subResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, ResTypeFilter: []resourcecommon.ResType{2, 2}, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(subResp.Data), []int64{2004}) {
		t.Fatalf("unexpected resource sub type filter: %v err=%v", resourceIDs(subResp.Data), err)
	}
	// search all (-1) subtype
	allSubResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, ResTypeFilter: []resourcecommon.ResType{2, resourcecommon.ResType(-1)}, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(allSubResp.Data), []int64{2004, 2003}) {
		t.Fatalf("unexpected resource all subtype filter: %v err=%v", resourceIDs(allSubResp.Data), err)
	}
	// publish status filter
	pubResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, PublishStatusFilter: resourcecommon.PublishStatus(1), Limit: 10})
	if err != nil || !equalIDs(resourceIDs(pubResp.Data), []int64{2004, 2002, 2001}) {
		t.Fatalf("unexpected resource publish status filter: %v err=%v", resourceIDs(pubResp.Data), err)
	}

	// update (upsert) then delete
	upd := *resources[4]
	upd.APPID = ptr.Of(int64(0))
	upd.Name = ptr.Of("移动后的资源")
	upd.UpdateTimeMS = ptr.Of(int64(6000))
	sendResourceEvent(t, ctx, entity.Updated, &upd)
	upResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Name: "移动后", Limit: 10})
	if err != nil || !equalIDs(resourceIDs(upResp.Data), []int64{2005}) {
		t.Fatalf("unexpected resource updated: %v err=%v", resourceIDs(upResp.Data), err)
	}
	appAfter, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{APPID: pgSearchResourceAppID, Limit: 10})
	if err != nil || len(appAfter.Data) != 0 || appAfter.TotalHits == nil || *appAfter.TotalHits != 0 {
		t.Fatalf("expected app search empty after move: %v err=%v", appAfter, err)
	}

	sendResourceEvent(t, ctx, entity.Deleted, &entity.ResourceDocument{ResID: 2003})
	delResp, err := svc.SearchResources(ctx, &entity.SearchResourcesRequest{SpaceID: pgSearchResourceSpaceID, Limit: 10})
	if err != nil || !equalIDs(resourceIDs(delResp.Data), []int64{2005, 2004, 2002, 2001}) || delResp.TotalHits == nil || *delResp.TotalHits != 4 {
		t.Fatalf("unexpected resources after delete: %v err=%v", resourceIDs(delResp.Data), err)
	}
}
