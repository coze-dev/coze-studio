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
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/api/model/data/database/table"
	database "github.com/coze-dev/coze-studio/backend/crossdomain/database/model"
	entity2 "github.com/coze-dev/coze-studio/backend/domain/memory/database/entity"
	"github.com/coze-dev/coze-studio/backend/infra/idgen"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	rdb2 "github.com/coze-dev/coze-studio/backend/infra/rdb/impl/rdb"
	"github.com/coze-dev/coze-studio/backend/infra/sqlparser"
	sqlparserImpl "github.com/coze-dev/coze-studio/backend/infra/sqlparser/impl/sqlparser"
	storageMock "github.com/coze-dev/coze-studio/backend/internal/mock/infra/storage"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

type pgTestIDGen struct {
	base int64
	seq  atomic.Int64
}

func newPGTestIDGen() *pgTestIDGen {
	return &pgTestIDGen{base: time.Now().UnixNano()}
}

func (g *pgTestIDGen) GenID(ctx context.Context) (int64, error) {
	return g.base + g.seq.Add(1), nil
}

func (g *pgTestIDGen) GenMultiIDs(ctx context.Context, count int) ([]int64, error) {
	out := make([]int64, count)
	for i := range out {
		out[i] = g.base + g.seq.Add(1)
	}
	return out, nil
}

var _ idgen.IDGenerator = (*pgTestIDGen)(nil)

func openMemoryDBTestPG(t *testing.T) (*gorm.DB, Database) {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	sqlparser.New = sqlparserImpl.NewPostgresSQLParser
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	idGen := newPGTestIDGen()
	rdbSvc := rdb2.NewPostgresService(db, idGen)
	ctrl := gomock.NewController(t)
	mockStorage := storageMock.NewMockStorage(ctrl)
	mockStorage.EXPECT().GetObjectUrl(gomock.Any(), gomock.Any()).Return("URL_ADDRESS", nil).AnyTimes()
	mockStorage.EXPECT().GetObject(gomock.Any(), gomock.Any()).Return([]byte("test text"), nil).AnyTimes()
	mockStorage.EXPECT().PutObject(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	return db, NewService(rdbSvc, db, idGen, mockStorage, nil)
}

func toPGString(v interface{}) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case []byte:
		return string(val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

func TestPostgresMemoryDatabaseLifecycle(t *testing.T) {
	ctx := context.Background()
	db, svc := openMemoryDBTestPG(t)

	tableName := fmt.Sprintf("pg_db_table_%d", time.Now().UnixNano())
	createResp, err := svc.CreateDatabase(ctx, &CreateDatabaseRequest{
		Database: &entity2.Database{
			SpaceID:   1,
			CreatorID: 1001,
			TableName: tableName,
			FieldList: []*database.FieldItem{
				{Name: "id_custom", Type: table.FieldItemType_Number, MustRequired: true},
				{Name: "name", Type: table.FieldItemType_Text, MustRequired: true},
				{Name: "score", Type: table.FieldItemType_Float},
				{Name: "date", Type: table.FieldItemType_Date},
			},
		},
	})
	if err != nil {
		t.Fatalf("create database: %v", err)
	}
	if createResp.Database == nil || createResp.Database.ActualTableName == "" {
		t.Fatalf("unexpected create response: %+v", createResp)
	}
	physicalTable := createResp.Database.ActualTableName
	defer func() {
		var draftPhysical, onlinePhysical string
		db.Raw(`SELECT actual_table_name FROM draft_database_info WHERE table_name = ? AND creator_id = 1001 LIMIT 1`, tableName).Scan(&draftPhysical)
		db.Raw(`SELECT actual_table_name FROM online_database_info WHERE table_name = ? AND creator_id = 1001 LIMIT 1`, tableName).Scan(&onlinePhysical)
		for _, name := range []string{physicalTable, draftPhysical, onlinePhysical} {
			if name != "" {
				db.Exec(`DROP TABLE IF EXISTS "` + name + `"`)
			}
		}
		db.Exec(`DELETE FROM draft_database_info WHERE table_name = ?`, tableName)
		db.Exec(`DELETE FROM online_database_info WHERE table_name = ?`, tableName)
	}()

	var exists bool
	if err := db.Raw(`SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = ?
	)`, physicalTable).Scan(&exists).Error; err != nil {
		t.Fatalf("check physical table: %v", err)
	}
	if !exists {
		t.Fatalf("physical table %s not found", physicalTable)
	}

	// INSERT via structured operate
	insertResp, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Insert,
		UpsertRows: []*database.UpsertRow{
			buildPGRow(createResp.Database),
			buildPGRow(createResp.Database),
		},
		SQLParams: []*database.SQLParamVal{
			{Value: ptr.Of("111")}, {Value: ptr.Of("Alice")}, {Value: ptr.Of("85.5")},
			{Value: ptr.Of("112")}, {Value: ptr.Of("Bob")}, {Value: ptr.Of("90.5")},
		},
		UserID:  "1001",
		SpaceID: 1,
	})
	if err != nil {
		t.Fatalf("insert via execute sql: %v", err)
	}
	if insertResp.RowsAffected == nil || *insertResp.RowsAffected != 2 {
		t.Fatalf("expected 2 affected rows, got %+v", insertResp.RowsAffected)
	}
	if len(insertResp.Records) != 2 {
		t.Fatalf("expected 2 inserted records, got %d", len(insertResp.Records))
	}

	// SELECT with conditions: IS NOT NULL / IN / OR
	limit := int64(10)
	selectReq := func(cond *database.ComplexCondition, params ...*database.SQLParamVal) *ExecuteSQLResponse {
		resp, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
			DatabaseID:  createResp.Database.ID,
			TableType:   table.TableType_OnlineTable,
			OperateType: database.OperateType_Select,
			Limit:       &limit,
			UserID:      "1001",
			SpaceID:     1,
			Condition:   cond,
			SQLParams:   params,
			OrderByList: []database.OrderBy{{Field: "id_custom", Direction: table.SortDirection_Desc}},
		})
		if err != nil {
			t.Fatalf("select: %v", err)
		}
		return resp
	}

	all := selectReq(nil)
	if len(all.Records) != 2 {
		t.Fatalf("expected 2 rows, got %d: %+v", len(all.Records), all.Records)
	}
	if toPGString(all.Records[0]["name"]) != "Bob" {
		t.Fatalf("expected first row Bob, got %+v", all.Records[0])
	}
	if all.Records[0][database.DefaultIDDisplayColName] == nil {
		t.Fatalf("expected default id column, got %+v", all.Records[0])
	}

	// IS NOT NULL
	notNull := selectReq(&database.ComplexCondition{
		Conditions: []*database.Condition{{Left: "name", Operation: database.Operation_IS_NOT_NULL}},
		Logic:      database.Logic_And,
	})
	if len(notNull.Records) != 2 {
		t.Fatalf("expected 2 rows for IS NOT NULL, got %d", len(notNull.Records))
	}
	// IS NULL on score returns none
	isNull := selectReq(&database.ComplexCondition{
		Conditions: []*database.Condition{{Left: "score", Operation: database.Operation_IS_NULL}},
		Logic:      database.Logic_And,
	})
	if len(isNull.Records) != 0 {
		t.Fatalf("expected 0 rows for IS NULL, got %d", len(isNull.Records))
	}

	// IN
	inResp := selectReq(&database.ComplexCondition{
		Conditions: []*database.Condition{{Left: "name", Operation: database.Operation_IN, Right: "(?,?)"}},
		Logic:      database.Logic_And,
	}, &database.SQLParamVal{Value: ptr.Of("Alice")}, &database.SQLParamVal{Value: ptr.Of("Bob")})
	if len(inResp.Records) != 2 {
		t.Fatalf("expected 2 rows for IN, got %d", len(inResp.Records))
	}

	// OR
	orResp := selectReq(&database.ComplexCondition{
		Conditions: []*database.Condition{
			{Left: "name", Operation: database.Operation_EQUAL, Right: "?"},
			{Left: "score", Operation: database.Operation_EQUAL, Right: "?"},
		},
		Logic: database.Logic_Or,
	}, &database.SQLParamVal{Value: ptr.Of("Alice")}, &database.SQLParamVal{Value: ptr.Of("100")})
	if len(orResp.Records) != 1 || toPGString(orResp.Records[0]["name"]) != "Alice" {
		t.Fatalf("unexpected OR rows: %+v", orResp.Records)
	}

	// UPDATE via structured operate
	updResp, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Update,
		UpsertRows:  []*database.UpsertRow{buildPGUpdateRow(createResp.Database)},
		SQLParams:   []*database.SQLParamVal{{Value: ptr.Of("90")}, {Value: ptr.Of("Alice")}},
		Condition: &database.ComplexCondition{
			Conditions: []*database.Condition{{Left: "name", Operation: database.Operation_EQUAL, Right: "?"}},
			Logic:      database.Logic_And,
		},
		UserID:  "1001",
		SpaceID: 1,
	})
	if err != nil {
		t.Fatalf("update via execute sql: %v", err)
	}
	if updResp.RowsAffected == nil || *updResp.RowsAffected != 1 {
		t.Fatalf("expected 1 updated row, got %+v", updResp.RowsAffected)
	}

	// DELETE via structured operate
	delResp, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Delete,
		Condition: &database.ComplexCondition{
			Conditions: []*database.Condition{{Left: "name", Operation: database.Operation_EQUAL, Right: "?"}},
			Logic:      database.Logic_And,
		},
		SQLParams: []*database.SQLParamVal{{Value: ptr.Of("Bob")}},
		UserID:    "1001",
		SpaceID:   1,
	})
	if err != nil {
		t.Fatalf("delete via execute sql: %v", err)
	}
	if delResp.RowsAffected == nil || *delResp.RowsAffected != 1 {
		t.Fatalf("expected 1 deleted row, got %+v", delResp.RowsAffected)
	}

	remaining := selectReq(nil)
	if len(remaining.Records) != 1 || toPGString(remaining.Records[0]["score"]) != "90" {
		t.Fatalf("unexpected remaining rows: %+v", remaining.Records)
	}

	// Custom SQL through parser: parameterized INSERT / SELECT / UPDATE / DELETE using logical table name
	customInsert, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Custom,
		SQL:         ptr.Of("INSERT INTO " + tableName + " (id_custom, name, score) VALUES (?, ?, ?)"),
		SQLParams:   []*database.SQLParamVal{{Value: ptr.Of("113")}, {Value: ptr.Of("Carol")}, {Value: ptr.Of("77.5")}},
		UserID:      "1001",
		SpaceID:     1,
	})
	if err != nil {
		t.Fatalf("custom insert: %v", err)
	}
	if len(customInsert.Records) != 1 || customInsert.Records[0][database.DefaultIDDisplayColName] == nil {
		t.Fatalf("unexpected custom insert response: %+v", customInsert.Records)
	}

	customSelect, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Custom,
		SQL:         ptr.Of("SELECT name, score FROM " + tableName + " WHERE name = ? AND score > ?"),
		SQLParams:   []*database.SQLParamVal{{Value: ptr.Of("Carol")}, {Value: ptr.Of("50")}},
		UserID:      "1001",
		SpaceID:     1,
	})
	if err != nil {
		t.Fatalf("custom select: %v", err)
	}
	if len(customSelect.Records) != 1 || toPGString(customSelect.Records[0]["name"]) != "Carol" {
		t.Fatalf("unexpected custom select rows: %+v", customSelect.Records)
	}

	customUpdate, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Custom,
		SQL:         ptr.Of("UPDATE " + tableName + " SET score = ? WHERE name = ?"),
		SQLParams:   []*database.SQLParamVal{{Value: ptr.Of("88.5")}, {Value: ptr.Of("Carol")}},
		UserID:      "1001",
		SpaceID:     1,
	})
	if err != nil {
		t.Fatalf("custom update: %v", err)
	}
	if customUpdate.RowsAffected == nil || *customUpdate.RowsAffected != 1 {
		t.Fatalf("expected 1 affected row for custom update, got %+v", customUpdate.RowsAffected)
	}

	customDelete, err := svc.ExecuteSQL(ctx, &ExecuteSQLRequest{
		DatabaseID:  createResp.Database.ID,
		TableType:   table.TableType_OnlineTable,
		OperateType: database.OperateType_Custom,
		SQL:         ptr.Of("DELETE FROM " + tableName + " WHERE name = ?"),
		SQLParams:   []*database.SQLParamVal{{Value: ptr.Of("Carol")}},
		UserID:      "1001",
		SpaceID:     1,
	})
	if err != nil {
		t.Fatalf("custom delete: %v", err)
	}
	if customDelete.RowsAffected == nil || *customDelete.RowsAffected != 1 {
		t.Fatalf("expected 1 affected row for custom delete, got %+v", customDelete.RowsAffected)
	}

	final := selectReq(nil)
	if len(final.Records) != 1 || toPGString(final.Records[0]["name"]) != "Alice" {
		t.Fatalf("unexpected final rows: %+v", final.Records)
	}
}

func buildPGRow(db *entity2.Database) *database.UpsertRow {
	fieldMap := map[string]string{}
	for _, f := range db.FieldList {
		fieldMap[f.Name] = fmt.Sprintf("%d", f.AlterID)
	}
	return &database.UpsertRow{Records: []*database.Record{
		{FieldId: fieldMap["id_custom"], FieldValue: "?"},
		{FieldId: fieldMap["name"], FieldValue: "?"},
		{FieldId: fieldMap["score"], FieldValue: "?"},
	}}
}

func buildPGUpdateRow(db *entity2.Database) *database.UpsertRow {
	fieldMap := map[string]string{}
	for _, f := range db.FieldList {
		fieldMap[f.Name] = fmt.Sprintf("%d", f.AlterID)
	}
	return &database.UpsertRow{Records: []*database.Record{
		{FieldId: fieldMap["score"], FieldValue: "?"},
	}}
}
