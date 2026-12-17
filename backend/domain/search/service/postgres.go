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
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"gorm.io/gorm"

	appcommon "github.com/coze-dev/coze-studio/backend/api/model/app/intelligence/common"
	resourcecommon "github.com/coze-dev/coze-studio/backend/api/model/resource/common"
	model "github.com/coze-dev/coze-studio/backend/crossdomain/search/model"
	"github.com/coze-dev/coze-studio/backend/domain/search/entity"
	searchstorepgvector "github.com/coze-dev/coze-studio/backend/infra/document/searchstore/impl/pgvector"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

func pgDefaultDB() (*gorm.DB, error) {
	return searchstorepgvector.DefaultDB()
}

// escapeLike escapes LIKE/ILIKE wildcard characters so that user input is
// matched literally (same semantics as an Elasticsearch contains query).
func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}

// resTypeSearchAll is the sentinel value meaning "all resource types".
const resTypeSearchAll = -1

type projectRow struct {
	ID             int64  `gorm:"column:id"`
	Type           int64  `gorm:"column:type"`
	Status         int64  `gorm:"column:status"`
	Name           string `gorm:"column:name"`
	SpaceID        int64  `gorm:"column:space_id"`
	OwnerID        int64  `gorm:"column:owner_id"`
	HasPublished   int64  `gorm:"column:has_published"`
	IsFav          int64  `gorm:"column:is_fav"`
	IsRecentlyOpen int64  `gorm:"column:is_recently_open"`
	CreateTimeMS   int64  `gorm:"column:create_time_ms"`
	UpdateTimeMS   int64  `gorm:"column:update_time_ms"`
	PublishTimeMS  int64  `gorm:"column:publish_time_ms"`
	FavTimeMS      int64  `gorm:"column:fav_time_ms"`
	RecentlyOpenMS int64  `gorm:"column:recently_open_ms"`
}

const projectSelectColumns = "id, type, status, name, space_id, owner_id, has_published, is_fav, is_recently_open, " +
	"create_time_ms, update_time_ms, publish_time_ms, fav_time_ms, recently_open_ms"

func (p *projectRow) toDocument() *entity.ProjectDocument {
	return &entity.ProjectDocument{
		ID:             p.ID,
		Type:           intCommonType(p.Type),
		Status:         intCommonStatus(p.Status),
		Name:           ptr.Of(p.Name),
		SpaceID:        ptr.Of(p.SpaceID),
		OwnerID:        ptr.Of(p.OwnerID),
		HasPublished:   ptr.Of(int(p.HasPublished)),
		CreateTimeMS:   ptr.Of(p.CreateTimeMS),
		UpdateTimeMS:   ptr.Of(p.UpdateTimeMS),
		PublishTimeMS:  ptr.Of(p.PublishTimeMS),
		RecentlyOpenMS: ptr.Of(p.RecentlyOpenMS),
		FavTimeMS:      ptr.Of(p.FavTimeMS),
		IsFav:          ptr.Of(int(p.IsFav)),
		IsRecentlyOpen: ptr.Of(int(p.IsRecentlyOpen)),
	}
}

func (s *searchImpl) searchProjectsPG(ctx context.Context, req *entity.SearchProjectsRequest) (*entity.SearchProjectsResponse, error) {
	db, err := pgDefaultDB()
	if err != nil {
		return nil, err
	}

	where := make([]string, 0, 8)
	args := make([]any, 0, 8)

	if req.ProjectID != 0 {
		where = append(where, "id = ?")
		args = append(args, req.ProjectID)
	} else {
		where = append(where, "space_id = ?")
		args = append(args, req.SpaceID)
	}

	if req.Name != "" {
		where = append(where, "name ILIKE '%' || ? || '%'")
		args = append(args, escapeLike(req.Name))
	}
	if req.IsPublished {
		where = append(where, "has_published = ?")
		args = append(args, 1)
	}
	if req.IsFav {
		where = append(where, "is_fav = ?")
		args = append(args, 1)
	}
	if req.IsRecentlyOpen {
		where = append(where, "is_recently_open = ?")
		args = append(args, 1)
	}
	if req.OwnerID > 0 {
		where = append(where, "owner_id = ?")
		args = append(args, req.OwnerID)
	}
	if len(req.Status) > 0 {
		statuses := make([]int64, 0, len(req.Status))
		for _, st := range req.Status {
			statuses = append(statuses, int64(st))
		}
		where = append(where, "status IN ?")
		args = append(args, statuses)
	}
	if len(req.Types) > 0 {
		types := make([]int64, 0, len(req.Types))
		for _, tp := range req.Types {
			types = append(types, int64(tp))
		}
		where = append(where, "type IN ?")
		args = append(args, types)
	}

	reqLimit := 100
	if req.Limit > 0 {
		reqLimit = int(req.Limit)
	}

	orderField := req.OrderFiledName
	if orderField == "" {
		orderField = model.FieldOfUpdateTime
		req.OrderFiledName = orderField
	}
	orderColumn := projectOrderColumn(orderField)
	orderDir := "DESC"
	if req.OrderAsc {
		orderDir = "ASC"
	}

	if req.Cursor != "" && req.Cursor != "0" {
		cursorVal, err := strconv.ParseInt(req.Cursor, 10, 64)
		if err != nil {
			cursorVal = 0
		}
		if req.OrderAsc {
			where = append(where, fmt.Sprintf("%s > ?", orderColumn))
		} else {
			where = append(where, fmt.Sprintf("%s < ?", orderColumn))
		}
		args = append(args, cursorVal)
	}

	query := fmt.Sprintf("SELECT %s FROM project_draft WHERE %s ORDER BY %s %s, id %s LIMIT %d",
		projectSelectColumns, strings.Join(where, " AND "), orderColumn, orderDir, orderDir, reqLimit+1)

	rows := make([]projectRow, 0, reqLimit+1)
	if err := db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	hasMore := len(rows) > reqLimit
	if hasMore {
		rows = rows[:reqLimit]
	}

	docs := make([]*entity.ProjectDocument, 0, len(rows))
	for i := range rows {
		docs = append(docs, rows[i].toDocument())
	}

	nextCursor := ""
	if len(docs) > 0 {
		nextCursor = formatProjectNextCursor(req.OrderFiledName, docs[len(docs)-1])
	}
	if nextCursor == "" {
		hasMore = false
	}

	return &entity.SearchProjectsResponse{
		Data:       docs,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

func projectOrderColumn(field string) string {
	switch field {
	case model.FieldOfCreateTime:
		return "create_time_ms"
	case model.FieldOfUpdateTime:
		return "update_time_ms"
	case model.FieldOfPublishTime:
		return "publish_time_ms"
	case model.FieldOfFavTime:
		return "fav_time_ms"
	case model.FieldOfRecentlyOpenTime:
		return "recently_open_ms"
	default:
		return "update_time_ms"
	}
}

type resourceRow struct {
	ResID         int64         `gorm:"column:res_id"`
	ResType       int64         `gorm:"column:res_type"`
	ResSubType    sql.NullInt64 `gorm:"column:res_sub_type"`
	Name          string        `gorm:"column:name"`
	OwnerID       int64         `gorm:"column:owner_id"`
	SpaceID       int64         `gorm:"column:space_id"`
	APPID         int64         `gorm:"column:app_id"`
	BizStatus     sql.NullInt64 `gorm:"column:biz_status"`
	PublishStatus sql.NullInt64 `gorm:"column:publish_status"`
	CreateTimeMS  int64         `gorm:"column:create_time_ms"`
	UpdateTimeMS  int64         `gorm:"column:update_time_ms"`
	PublishTimeMS int64         `gorm:"column:publish_time_ms"`
}

const resourceSelectColumns = "res_id, res_type, res_sub_type, name, owner_id, space_id, app_id, biz_status, publish_status, create_time_ms, update_time_ms, publish_time_ms"

func (r *resourceRow) toDocument() *entity.ResourceDocument {
	doc := &entity.ResourceDocument{
		ResID:         r.ResID,
		ResType:       resourceCommonResType(r.ResType),
		Name:          ptr.Of(r.Name),
		OwnerID:       ptr.Of(r.OwnerID),
		SpaceID:       ptr.Of(r.SpaceID),
		APPID:         ptr.Of(r.APPID),
		CreateTimeMS:  ptr.Of(r.CreateTimeMS),
		UpdateTimeMS:  ptr.Of(r.UpdateTimeMS),
		PublishTimeMS: ptr.Of(r.PublishTimeMS),
	}
	if r.ResSubType.Valid {
		doc.ResSubType = ptr.Of(int32(r.ResSubType.Int64))
	}
	if r.BizStatus.Valid {
		doc.BizStatus = ptr.Of(r.BizStatus.Int64)
	}
	if r.PublishStatus.Valid {
		doc.PublishStatus = ptr.Of(resourceCommonPublishStatus(r.PublishStatus.Int64))
	}
	return doc
}

func (s *searchImpl) searchResourcesPG(ctx context.Context, req *entity.SearchResourcesRequest) (*entity.SearchResourcesResponse, error) {
	db, err := pgDefaultDB()
	if err != nil {
		return nil, err
	}

	filters := make([]string, 0, 8)
	args := make([]any, 0, 8)

	if req.APPID > 0 {
		filters = append(filters, "app_id = ?")
		args = append(args, req.APPID)
	} else {
		filters = append(filters, "space_id = ?")
		args = append(args, req.SpaceID)
		filters = append(filters, "(app_id IS NULL OR app_id = 0)")
	}

	if req.Name != "" {
		filters = append(filters, "name ILIKE '%' || ? || '%'")
		args = append(args, escapeLike(req.Name))
	}
	if req.OwnerID > 0 {
		filters = append(filters, "owner_id = ?")
		args = append(args, req.OwnerID)
	}
	if len(req.ResTypeFilter) == 1 && int(req.ResTypeFilter[0]) != resTypeSearchAll {
		filters = append(filters, "res_type = ?")
		args = append(args, int64(req.ResTypeFilter[0]))
	}
	if len(req.ResTypeFilter) == 2 {
		resType := req.ResTypeFilter[0]
		resSubType := int(req.ResTypeFilter[1])
		filters = append(filters, "res_type = ?")
		args = append(args, int64(resType))
		if resSubType != resTypeSearchAll {
			filters = append(filters, "res_sub_type = ?")
			args = append(args, resSubType)
		}
	}
	if req.PublishStatusFilter != 0 {
		filters = append(filters, "publish_status = ?")
		args = append(args, int64(req.PublishStatusFilter))
	}

	// total hits are computed on the base filters (cursor / page are ignored),
	// mirroring Elasticsearch total hits semantics.
	totalSQL := fmt.Sprintf("SELECT COUNT(*) FROM coze_resource WHERE %s", strings.Join(filters, " AND "))
	var total int64
	if err := db.WithContext(ctx).Raw(totalSQL, args...).Scan(&total).Error; err != nil {
		return nil, err
	}

	reqLimit := 100
	if req.Limit > 0 {
		reqLimit = int(req.Limit)
	}

	orderField := req.OrderFiledName
	if orderField == "" {
		orderField = model.FieldOfUpdateTime
		req.OrderFiledName = orderField
	}
	orderColumn := resourceOrderColumn(orderField)
	orderDir := "DESC"
	if req.OrderAsc {
		orderDir = "ASC"
	}

	queryArgs := make([]any, 0, len(args)+2)
	queryArgs = append(queryArgs, args...)
	limitClause := ""
	if req.Page != nil {
		page := *req.Page
		if page <= 0 {
			page = 1
		}
		offset := int(page-1) * reqLimit
		limitClause = fmt.Sprintf(" LIMIT %d OFFSET %d", reqLimit+1, offset)
	} else {
		if req.Cursor != "" && req.Cursor != "0" {
			cursorVal, err := strconv.ParseInt(req.Cursor, 10, 64)
			if err != nil {
				cursorVal = 0
			}
			if req.OrderAsc {
				filters = append(filters, fmt.Sprintf("%s > ?", orderColumn))
			} else {
				filters = append(filters, fmt.Sprintf("%s < ?", orderColumn))
			}
			queryArgs = append(queryArgs, cursorVal)
		}
		limitClause = fmt.Sprintf(" LIMIT %d", reqLimit+1)
	}

	query := fmt.Sprintf("SELECT %s FROM coze_resource WHERE %s ORDER BY %s %s, res_id %s%s",
		resourceSelectColumns, strings.Join(filters, " AND "), orderColumn, orderDir, orderDir, limitClause)

	rows := make([]resourceRow, 0, reqLimit+1)
	if err := db.WithContext(ctx).Raw(query, queryArgs...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	hasMore := len(rows) > reqLimit
	if hasMore {
		rows = rows[:reqLimit]
	}

	docs := make([]*entity.ResourceDocument, 0, len(rows))
	for i := range rows {
		docs = append(docs, rows[i].toDocument())
	}

	nextCursor := ""
	if len(docs) > 0 {
		nextCursor = formatResourceNextCursor(req.OrderFiledName, docs[len(docs)-1])
	}
	if nextCursor == "" {
		hasMore = false
	}

	return &entity.SearchResourcesResponse{
		Data:       docs,
		TotalHits:  ptr.Of(total),
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

func resourceOrderColumn(field string) string {
	switch field {
	case model.FieldOfCreateTime:
		return "create_time_ms"
	case model.FieldOfUpdateTime:
		return "update_time_ms"
	case model.FieldOfPublishTime:
		return "publish_time_ms"
	default:
		return "update_time_ms"
	}
}

// ---------------------------------------------------------------------------
// PostgreSQL index handlers (project_draft / coze_resource wide tables)
// ---------------------------------------------------------------------------

func indexProjectPG(ctx context.Context, ev *entity.ProjectDomainEvent) error {
	if ev.Project == nil {
		return fmt.Errorf("project is nil")
	}
	db, err := pgDefaultDB()
	if err != nil {
		return err
	}
	doc := ev.Project
	switch ev.OpType {
	case entity.Created, entity.Updated:
		// Project events are partial updates (e.g. a rename event only carries id/name/type).
		// Only overwrite columns that are actually provided by the event, otherwise
		// space_id/owner_id/status/timestamps would be reset to zero and the project
		// would disappear from space/owner filtered queries.
		const q = `INSERT INTO project_draft
			(id, type, status, name, space_id, owner_id, has_published, is_fav, is_recently_open,
			 create_time_ms, update_time_ms, publish_time_ms, fav_time_ms, recently_open_ms, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())
			ON CONFLICT (id) DO UPDATE SET %s`
		hasPublished := 0
		if doc.HasPublished != nil {
			hasPublished = *doc.HasPublished
		}
		isRecentlyOpen := 0
		if doc.IsRecentlyOpen != nil {
			isRecentlyOpen = *doc.IsRecentlyOpen
		}
		isFav := 0
		if doc.GetIsFav() {
			isFav = 1
		}
		set := []string{"updated_at = NOW()"}
		if doc.Type != 0 {
			set = append(set, "type = EXCLUDED.type")
		}
		if doc.Status != 0 {
			set = append(set, "status = EXCLUDED.status")
		}
		if doc.Name != nil {
			set = append(set, "name = EXCLUDED.name")
		}
		if doc.SpaceID != nil {
			set = append(set, "space_id = EXCLUDED.space_id")
		}
		if doc.OwnerID != nil {
			set = append(set, "owner_id = EXCLUDED.owner_id")
		}
		if doc.HasPublished != nil {
			set = append(set, "has_published = EXCLUDED.has_published")
		}
		if doc.IsFav != nil {
			set = append(set, "is_fav = EXCLUDED.is_fav")
		}
		if doc.IsRecentlyOpen != nil {
			set = append(set, "is_recently_open = EXCLUDED.is_recently_open")
		}
		if doc.CreateTimeMS != nil {
			set = append(set, "create_time_ms = EXCLUDED.create_time_ms")
		}
		if doc.UpdateTimeMS != nil {
			set = append(set, "update_time_ms = EXCLUDED.update_time_ms")
		}
		if doc.PublishTimeMS != nil {
			set = append(set, "publish_time_ms = EXCLUDED.publish_time_ms")
		}
		if doc.FavTimeMS != nil {
			set = append(set, "fav_time_ms = EXCLUDED.fav_time_ms")
		}
		if doc.RecentlyOpenMS != nil {
			set = append(set, "recently_open_ms = EXCLUDED.recently_open_ms")
		}
		if err := db.WithContext(ctx).Exec(fmt.Sprintf(q, strings.Join(set, ", ")),
			doc.ID, int64(doc.Type), int64(doc.Status), doc.GetName(), doc.GetSpaceID(), doc.GetOwnerID(),
			hasPublished, isFav, isRecentlyOpen,
			doc.GetCreateTime(), doc.GetUpdateTime(), doc.GetPublishTime(), doc.GetFavTime(), doc.GetRecentlyOpenTime(),
		).Error; err != nil {
			return err
		}
		return nil
	case entity.Deleted:
		return db.WithContext(ctx).Exec("DELETE FROM project_draft WHERE id = ?", doc.ID).Error
	default:
		return fmt.Errorf("unexpected op type: %v", ev.OpType)
	}
}

func indexResourcePG(ctx context.Context, opType entity.OpType, r *entity.ResourceDocument) error {
	if r == nil {
		return fmt.Errorf("resource is nil")
	}
	db, err := pgDefaultDB()
	if err != nil {
		return err
	}
	switch opType {
	case entity.Created, entity.Updated:
		// Resource events can also be partial updates; preserve columns not carried by the event.
		const q = `INSERT INTO coze_resource
			(res_id, res_type, res_sub_type, name, owner_id, space_id, app_id, biz_status, publish_status,
			 create_time_ms, update_time_ms, publish_time_ms, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())
			ON CONFLICT (res_id) DO UPDATE SET %s`
		spaceID := int64(0)
		if r.SpaceID != nil {
			spaceID = *r.SpaceID
		}
		appID := int64(0)
		if r.APPID != nil {
			appID = *r.APPID
		}
		var resSubType any
		if r.ResSubType != nil {
			resSubType = *r.ResSubType
		}
		var bizStatus any
		if r.BizStatus != nil {
			bizStatus = *r.BizStatus
		}
		var publishStatus any
		if r.PublishStatus != nil {
			publishStatus = *r.PublishStatus
		}
		set := []string{"updated_at = NOW()"}
		if r.ResType != 0 {
			set = append(set, "res_type = EXCLUDED.res_type")
		}
		if r.ResSubType != nil {
			set = append(set, "res_sub_type = EXCLUDED.res_sub_type")
		}
		if r.Name != nil {
			set = append(set, "name = EXCLUDED.name")
		}
		if r.OwnerID != nil {
			set = append(set, "owner_id = EXCLUDED.owner_id")
		}
		if r.SpaceID != nil {
			set = append(set, "space_id = EXCLUDED.space_id")
		}
		if r.APPID != nil {
			set = append(set, "app_id = EXCLUDED.app_id")
		}
		if r.BizStatus != nil {
			set = append(set, "biz_status = EXCLUDED.biz_status")
		}
		if r.PublishStatus != nil {
			set = append(set, "publish_status = EXCLUDED.publish_status")
		}
		if r.CreateTimeMS != nil {
			set = append(set, "create_time_ms = EXCLUDED.create_time_ms")
		}
		if r.UpdateTimeMS != nil {
			set = append(set, "update_time_ms = EXCLUDED.update_time_ms")
		}
		if r.PublishTimeMS != nil {
			set = append(set, "publish_time_ms = EXCLUDED.publish_time_ms")
		}
		if err := db.WithContext(ctx).Exec(fmt.Sprintf(q, strings.Join(set, ", ")),
			r.ResID, int64(r.ResType), resSubType, r.GetName(), r.GetOwnerID(), spaceID, appID,
			bizStatus, publishStatus,
			r.GetCreateTime(), r.GetUpdateTime(), r.GetPublishTime(),
		).Error; err != nil {
			return err
		}
		return nil
	case entity.Deleted:
		return db.WithContext(ctx).Exec("DELETE FROM coze_resource WHERE res_id = ?", r.ResID).Error
	default:
		return fmt.Errorf("unexpected op type: %v", opType)
	}
}

// small wrappers to keep the conversion readable
func intCommonType(v int64) appcommon.IntelligenceType {
	return appcommon.IntelligenceType(v)
}

func intCommonStatus(v int64) appcommon.IntelligenceStatus {
	return appcommon.IntelligenceStatus(v)
}

func resourceCommonResType(v int64) resourcecommon.ResType {
	return resourcecommon.ResType(v)
}

func resourceCommonPublishStatus(v int64) resourcecommon.PublishStatus {
	return resourcecommon.PublishStatus(v)
}
