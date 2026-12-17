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

package rdb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/idgen"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	"github.com/coze-dev/coze-studio/backend/infra/rdb"
	"github.com/coze-dev/coze-studio/backend/infra/rdb/entity"
	sqlparsercontract "github.com/coze-dev/coze-studio/backend/infra/sqlparser"
	sqlparserImpl "github.com/coze-dev/coze-studio/backend/infra/sqlparser/impl/sqlparser"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

type testIDGen struct{}

func (testIDGen) GenID(ctx context.Context) (int64, error) {
	return time.Now().UnixNano(), nil
}

func (testIDGen) GenMultiIDs(ctx context.Context, counts int) ([]int64, error) {
	out := make([]int64, counts)
	for i := range out {
		out[i] = time.Now().UnixNano() + int64(i)
	}
	return out, nil
}

var _ idgen.IDGenerator = testIDGen{}

func openRDBTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	return db
}

func TestPostgresRDBLifecycle(t *testing.T) {
	db := openRDBTestDB(t)
	ctx := context.Background()
	oldParser := sqlparsercontract.New
	sqlparsercontract.New = sqlparserImpl.NewPostgresSQLParser
	defer func() { sqlparsercontract.New = oldParser }()
	svc := NewPostgresService(db, testIDGen{})

	tableName := fmt.Sprintf("table_pg_it_%d", time.Now().UnixNano())
	defer db.Exec("DROP TABLE IF EXISTS " + pgQuoteIdent(tableName))

	table := &entity.Table{
		Name: tableName,
		Columns: []*entity.Column{
			{Name: "f_1", DataType: entity.TypeVarchar, Comment: ptr.Of("名称")},
			{Name: "f_2", DataType: entity.TypeInt, NotNull: true, DefaultValue: ptr.Of("0"), Comment: ptr.Of("数量")},
			{Name: "f_3", DataType: entity.TypeBoolean, DefaultValue: ptr.Of("false")},
			{Name: "f_4", DataType: entity.TypeText, DefaultValue: ptr.Of("")},
			{Name: "f_5", DataType: entity.TypeTimestamp, DefaultValue: ptr.Of("CURRENT_TIMESTAMP")},
			{
				Name:          "id",
				DataType:      entity.TypeBigInt,
				NotNull:       true,
				AutoIncrement: true,
			},
			{Name: "uid", DataType: entity.TypeVarchar, NotNull: true},
			{Name: "cid", DataType: entity.TypeVarchar, NotNull: true},
			{Name: "create_time", DataType: entity.TypeTimestamp, NotNull: true, DefaultValue: ptr.Of("CURRENT_TIMESTAMP")},
		},
		Indexes: []*entity.Index{
			{Name: "PRIMARY", Type: entity.PrimaryKey, Columns: []string{"id"}},
			{Name: "idx_uid", Type: entity.NormalKey, Columns: []string{"uid", "cid"}},
			{Name: "uk_f1", Type: entity.UniqueKey, Columns: []string{"f_1"}},
		},
		Options: &entity.TableOption{Comment: ptr.Of("测试表")},
	}

	createResp, err := svc.CreateTable(ctx, &rdb.CreateTableRequest{Table: table})
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	if createResp.Table.Name != tableName {
		t.Fatalf("unexpected table name: %s", createResp.Table.Name)
	}

	gotTable, err := svc.GetTable(ctx, &rdb.GetTableRequest{TableName: tableName})
	if err != nil {
		t.Fatalf("get table: %v", err)
	}
	if gotTable.Table.Name != tableName {
		t.Fatalf("unexpected table name from catalog: %s", gotTable.Table.Name)
	}
	if gotTable.Table.Options == nil || gotTable.Table.Options.Comment == nil || *gotTable.Table.Options.Comment != "测试表" {
		t.Fatalf("unexpected table comment: %+v", gotTable.Table.Options)
	}
	if len(gotTable.Table.Columns) != len(table.Columns) {
		t.Fatalf("expected %d columns, got %d", len(table.Columns), len(gotTable.Table.Columns))
	}
	colByID := make(map[string]*entity.Column)
	for _, c := range gotTable.Table.Columns {
		colByID[c.Name] = c
	}
	if c := colByID["id"]; c == nil || !c.AutoIncrement || c.DataType != entity.TypeBigInt || !c.NotNull {
		t.Fatalf("unexpected id column: %+v", c)
	}
	if c := colByID["f_1"]; c == nil || c.DataType != entity.TypeVarchar || c.Length == nil || *c.Length != 255 || c.Comment == nil || *c.Comment != "名称" {
		t.Fatalf("unexpected f_1 column: %+v", c)
	}
	if c := colByID["f_2"]; c == nil || c.DataType != entity.TypeInt || !c.NotNull || c.DefaultValue == nil || *c.DefaultValue != "0" {
		t.Fatalf("unexpected f_2 column: %+v", c)
	}
	if c := colByID["f_3"]; c == nil || c.DataType != entity.TypeBoolean {
		t.Fatalf("unexpected f_3 column: %+v", c)
	}
	if c := colByID["create_time"]; c == nil || c.DataType != entity.TypeTimestamp || c.DefaultValue == nil || *c.DefaultValue != "CURRENT_TIMESTAMP" {
		t.Fatalf("unexpected create_time column: %+v (default=%v)", c, c.DefaultValue)
	}
	idxByCols := make(map[string]*entity.Index)
	for _, idx := range gotTable.Table.Indexes {
		idxByCols[fmt.Sprintf("%s:%v", idx.Name, idx.Columns)] = idx
	}
	if len(gotTable.Table.Indexes) != 3 {
		t.Fatalf("expected 3 indexes, got %d: %+v", len(gotTable.Table.Indexes), gotTable.Table.Indexes)
	}
	if _, ok := idxByCols["PRIMARY:[id]"]; !ok {
		t.Fatalf("primary index not found: %+v", gotTable.Table.Indexes)
	}
	if _, ok := idxByCols["idx_uid:[uid cid]"]; !ok {
		t.Fatalf("idx_uid not found: %+v", gotTable.Table.Indexes)
	}
	if _, ok := idxByCols["uk_f1:[f_1]"]; !ok {
		t.Fatalf("uk_f1 not found: %+v", gotTable.Table.Indexes)
	}

	// insert
	insertResp, err := svc.InsertData(ctx, &rdb.InsertDataRequest{
		TableName: tableName,
		Data: []map[string]interface{}{
			{"id": int64(1001), "f_1": "alice", "f_2": int64(10), "f_3": true, "f_4": "text-a", "uid": "u1", "cid": "c1"},
			{"id": int64(1002), "f_1": "bob", "f_2": int64(20), "f_3": false, "f_4": "text-b", "uid": "u1", "cid": "c2"},
			{"id": int64(1003), "f_1": "carol", "f_2": int64(30), "f_3": true, "f_4": "text-c", "uid": "u2", "cid": "c1"},
		},
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}
	if insertResp.AffectedRows != 3 {
		t.Fatalf("expected 3 affected rows, got %d", insertResp.AffectedRows)
	}

	// select with where/order/limit/offset
	selResp, err := svc.SelectData(ctx, &rdb.SelectDataRequest{
		TableName: tableName,
		Fields:    []string{"id", "f_1", "f_2"},
		Where: &rdb.ComplexCondition{
			Operator: entity.AND,
			Conditions: []*rdb.Condition{
				{Field: "uid", Operator: entity.OperatorEqual, Value: "u1"},
				{Field: "f_2", Operator: entity.OperatorGreaterEqual, Value: 10},
			},
		},
		OrderBy: []*rdb.OrderBy{{Field: "f_2", Direction: entity.SortDirectionDesc}},
		Limit:   ptr.Of(1),
		Offset:  ptr.Of(0),
	})
	if err != nil {
		t.Fatalf("select data: %v", err)
	}
	if selResp.Total != 2 {
		t.Fatalf("expected total 2, got %d", selResp.Total)
	}
	if len(selResp.ResultSet.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(selResp.ResultSet.Rows))
	}
	first := selResp.ResultSet.Rows[0]
	if first["f_1"] != "bob" {
		t.Fatalf("unexpected first row: %+v", first)
	}

	// IN condition with slice
	selResp, err = svc.SelectData(ctx, &rdb.SelectDataRequest{
		TableName: tableName,
		Where: &rdb.ComplexCondition{
			Conditions: []*rdb.Condition{
				{Field: "id", Operator: entity.OperatorIn, Value: []int64{1001, 1003}},
			},
		},
		OrderBy: []*rdb.OrderBy{{Field: "id", Direction: entity.SortDirectionAsc}},
	})
	if err != nil {
		t.Fatalf("select IN: %v", err)
	}
	if len(selResp.ResultSet.Rows) != 2 || selResp.ResultSet.Rows[1]["id"] != int64(1003) {
		t.Fatalf("unexpected IN result: %+v", selResp.ResultSet.Rows)
	}

	// nested conditions
	selResp, err = svc.SelectData(ctx, &rdb.SelectDataRequest{
		TableName: tableName,
		Where: &rdb.ComplexCondition{
			Operator: entity.OR,
			NestedConditions: []*rdb.ComplexCondition{
				{Operator: entity.AND, Conditions: []*rdb.Condition{{Field: "uid", Operator: entity.OperatorEqual, Value: "u1"}, {Field: "f_2", Operator: entity.OperatorEqual, Value: 10}}},
				{Operator: entity.AND, Conditions: []*rdb.Condition{{Field: "uid", Operator: entity.OperatorEqual, Value: "u2"}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("select nested: %v", err)
	}
	if selResp.Total != 2 {
		t.Fatalf("expected nested total 2, got %d", selResp.Total)
	}

	// update with limit
	updResp, err := svc.UpdateData(ctx, &rdb.UpdateDataRequest{
		TableName: tableName,
		Data:      map[string]interface{}{"f_2": 99},
		Where: &rdb.ComplexCondition{
			Conditions: []*rdb.Condition{{Field: "uid", Operator: entity.OperatorEqual, Value: "u1"}},
		},
		Limit: ptr.Of(1),
	})
	if err != nil {
		t.Fatalf("update with limit: %v", err)
	}
	if updResp.AffectedRows != 1 {
		t.Fatalf("expected 1 updated row, got %d", updResp.AffectedRows)
	}

	// upsert (default primary key)
	upsertResp, err := svc.UpsertData(ctx, &rdb.UpsertDataRequest{
		TableName: tableName,
		Data: []map[string]interface{}{
			{"id": int64(1001), "f_1": "alice-new", "f_2": int64(11), "f_3": true, "f_4": "text-a2", "uid": "u1", "cid": "c1"},
			{"id": int64(1004), "f_1": "dave", "f_2": int64(40), "f_3": false, "f_4": "text-d", "uid": "u3", "cid": "c3"},
		},
	})
	if err != nil {
		t.Fatalf("upsert data: %v", err)
	}
	if upsertResp.AffectedRows != 2 || upsertResp.InsertedRows != 1 || upsertResp.UpdatedRows != 1 || upsertResp.UnchangedRows != 0 {
		t.Fatalf("unexpected upsert response: %+v", upsertResp)
	}
	selResp, err = svc.SelectData(ctx, &rdb.SelectDataRequest{
		TableName: tableName,
		Where:     &rdb.ComplexCondition{Conditions: []*rdb.Condition{{Field: "id", Operator: entity.OperatorEqual, Value: int64(1001)}}},
	})
	if err != nil {
		t.Fatalf("select upserted: %v", err)
	}
	if selResp.ResultSet.Rows[0]["f_1"] != "alice-new" {
		t.Fatalf("upsert did not update: %+v", selResp.ResultSet.Rows[0])
	}

	// upsert via unique key
	updByKey, err := svc.UpsertData(ctx, &rdb.UpsertDataRequest{
		TableName: tableName,
		Keys:      []string{"f_1"},
		Data: []map[string]interface{}{
			{"id": int64(1005), "f_1": "dave-dup", "f_2": int64(41), "f_3": true, "f_4": "x", "uid": "u3", "cid": "c3"},
			{"id": int64(1006), "f_1": "erin", "f_2": int64(50), "f_3": true, "f_4": "y", "uid": "u4", "cid": "c4"},
		},
	})
	if err != nil {
		t.Fatalf("upsert by unique key: %v", err)
	}
	if updByKey.AffectedRows != 2 {
		t.Fatalf("unexpected upsert-by-key response: %+v", updByKey)
	}

	// alter table: add column, modify, rename, add index, drop column
	alterResp, err := svc.AlterTable(ctx, &rdb.AlterTableRequest{
		TableName: tableName,
		Operations: []*rdb.AlterTableOperation{
			{Action: entity.AddColumn, Column: &entity.Column{Name: "f_6", DataType: entity.TypeDouble, Comment: ptr.Of("新增列")}},
			{Action: entity.ModifyColumn, Column: &entity.Column{Name: "f_2", DataType: entity.TypeBigInt, NotNull: true, DefaultValue: ptr.Of("5"), Comment: ptr.Of("修改后")}},
			{Action: entity.RenameColumn, OldName: ptr.Of("f_6"), Column: &entity.Column{Name: "f_7"}},
			{Action: entity.AddIndex, Index: &entity.Index{Name: "idx_f7", Type: entity.NormalKey, Columns: []string{"f_7"}}},
			{Action: entity.AddColumn, Column: &entity.Column{Name: "f_8", DataType: entity.TypeText}},
			{Action: entity.DropColumn, Column: &entity.Column{Name: "f_8"}},
		},
	})
	if err != nil {
		t.Fatalf("alter table: %v", err)
	}
	altered := make(map[string]*entity.Column)
	for _, c := range alterResp.Table.Columns {
		altered[c.Name] = c
	}
	if _, ok := altered["f_6"]; ok {
		t.Fatalf("f_6 should be renamed")
	}
	if _, ok := altered["f_8"]; ok {
		t.Fatalf("f_8 should be dropped")
	}
	if c := altered["f_7"]; c == nil || c.DataType != entity.TypeDouble {
		t.Fatalf("unexpected f_7: %+v", c)
	}
	if c := altered["f_2"]; c == nil || c.DataType != entity.TypeBigInt || c.DefaultValue == nil || *c.DefaultValue != "5" {
		t.Fatalf("unexpected modified f_2: %+v", c)
	}

	// delete with where
	delResp, err := svc.DeleteData(ctx, &rdb.DeleteDataRequest{
		TableName: tableName,
		Where: &rdb.ComplexCondition{
			Conditions: []*rdb.Condition{{Field: "id", Operator: entity.OperatorEqual, Value: int64(1006)}},
		},
	})
	if err != nil {
		t.Fatalf("delete data: %v", err)
	}
	if delResp.AffectedRows != 1 {
		t.Fatalf("expected 1 deleted row, got %d", delResp.AffectedRows)
	}

	// delete with limit
	delResp, err = svc.DeleteData(ctx, &rdb.DeleteDataRequest{
		TableName: tableName,
		Where: &rdb.ComplexCondition{
			Conditions: []*rdb.Condition{{Field: "uid", Operator: entity.OperatorEqual, Value: "u3"}},
		},
		Limit: ptr.Of(1),
	})
	if err != nil {
		t.Fatalf("delete with limit: %v", err)
	}
	if delResp.AffectedRows != 1 {
		t.Fatalf("expected 1 deleted row with limit, got %d", delResp.AffectedRows)
	}

	// ExecuteSQL: select with ? params, $n params and slice expansion
	execResp, err := svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    "SELECT f_1 FROM " + pgQuoteIdent(tableName) + " WHERE id = ? AND uid = ?",
		Params: []interface{}{int64(1001), "u1"},
	})
	if err != nil {
		t.Fatalf("execute select with ? params: %v", err)
	}
	if len(execResp.ResultSet.Rows) != 1 || execResp.ResultSet.Rows[0]["f_1"] != "alice-new" {
		t.Fatalf("unexpected execute select result: %+v", execResp.ResultSet.Rows)
	}

	execResp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    "SELECT f_1 FROM " + pgQuoteIdent(tableName) + " WHERE id = $1 AND uid = $2",
		Params: []interface{}{int64(1001), "u1"},
	})
	if err != nil {
		t.Fatalf("execute select with $n params: %v", err)
	}
	if len(execResp.ResultSet.Rows) != 1 {
		t.Fatalf("unexpected execute select with $n result: %+v", execResp.ResultSet.Rows)
	}

	execResp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    "SELECT id FROM " + pgQuoteIdent(tableName) + " WHERE id IN ? ORDER BY id",
		Params: []interface{}{[]int64{1001, 1003}},
	})
	if err != nil {
		t.Fatalf("execute select with slice params: %v", err)
	}
	if len(execResp.ResultSet.Rows) != 2 {
		t.Fatalf("unexpected slice result: %+v", execResp.ResultSet.Rows)
	}

	execResp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    "INSERT INTO " + pgQuoteIdent(tableName) + " (id, f_1, f_2, f_3, f_4, uid, cid) VALUES (?, ?, ?, ?, ?, ?, ?)",
		Params: []interface{}{int64(1007), "frank", int64(7), true, "t", "u9", "c9"},
	})
	if err != nil {
		t.Fatalf("execute insert: %v", err)
	}
	if execResp.ResultSet.AffectedRows != 1 {
		t.Fatalf("expected 1 affected row, got %d", execResp.ResultSet.AffectedRows)
	}

	execResp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL: "UPDATE " + pgQuoteIdent(tableName) + " SET f_1 = 'frank2' WHERE id = 1007",
	})
	if err != nil {
		t.Fatalf("execute raw update: %v", err)
	}
	if execResp.ResultSet.AffectedRows != 1 {
		t.Fatalf("expected 1 updated row, got %d", execResp.ResultSet.AffectedRows)
	}

	// raw SQL type with literal placeholders must skip param binding
	execResp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:     "INSERT INTO " + pgQuoteIdent(tableName) + " (id, f_1, f_2, f_3, f_4, uid, cid) VALUES (1008, 'grace', 8, true, 'g', 'u10', 'c10')",
		SQLType: entity.SQLType_Raw,
	})
	if err != nil {
		t.Fatalf("execute raw insert: %v", err)
	}
	if execResp.ResultSet.AffectedRows != 1 {
		t.Fatalf("expected 1 affected row for raw insert, got %d", execResp.ResultSet.AffectedRows)
	}

	// drop table
	dropResp, err := svc.DropTable(ctx, &rdb.DropTableRequest{TableName: tableName, IfExists: true})
	if err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if !dropResp.Success {
		t.Fatalf("expected drop success")
	}
	// drop again with IfExists should not fail
	if _, err := svc.DropTable(ctx, &rdb.DropTableRequest{TableName: tableName, IfExists: true}); err != nil {
		t.Fatalf("drop table if exists again: %v", err)
	}
}

func TestPostgresRDBWithSQLParser(t *testing.T) {
	db := openRDBTestDB(t)
	ctx := context.Background()
	svc := NewPostgresService(db, testIDGen{})
	oldParser := sqlparsercontract.New
	sqlparsercontract.New = sqlparserImpl.NewPostgresSQLParser
	defer func() { sqlparsercontract.New = oldParser }()

	physicalName := fmt.Sprintf("table_pg_parser_%d", time.Now().UnixNano())
	defer db.Exec("DROP TABLE IF EXISTS " + pgQuoteIdent(physicalName))

	table := &entity.Table{
		Name: physicalName,
		Columns: []*entity.Column{
			{Name: "f_1", DataType: entity.TypeVarchar},
			{Name: "f_2", DataType: entity.TypeInt, DefaultValue: ptr.Of("0")},
			{Name: "id", DataType: entity.TypeBigInt, NotNull: true, AutoIncrement: true},
			{Name: "uid", DataType: entity.TypeVarchar, NotNull: true},
			{Name: "cid", DataType: entity.TypeVarchar, NotNull: true},
			{Name: "create_time", DataType: entity.TypeTimestamp, NotNull: true, DefaultValue: ptr.Of("CURRENT_TIMESTAMP")},
		},
		Indexes: []*entity.Index{
			{Name: "PRIMARY", Type: entity.PrimaryKey, Columns: []string{"id"}},
			{Name: "idx_uid", Type: entity.NormalKey, Columns: []string{"uid", "cid"}},
		},
	}
	if _, err := svc.CreateTable(ctx, &rdb.CreateTableRequest{Table: table}); err != nil {
		t.Fatalf("create table: %v", err)
	}

	mapping := map[string]sqlparsercontract.TableColumn{
		"users": {
			NewTableName: &physicalName,
			ColumnMap: map[string]string{
				"name": "f_1",
				"age":  "f_2",
				"id":   "id",
			},
		},
	}
	parser := sqlparserImpl.NewPostgresSQLParser()

	// INSERT via AddColumnsToInsertSQL (parameterized)
	insertSQL, err := parser.ParseAndModifySQL("INSERT INTO users (name, age) VALUES (?, ?)", mapping)
	if err != nil {
		t.Fatalf("parse insert: %v", err)
	}
	insertSQL, existing, err := parser.AddColumnsToInsertSQL(insertSQL,
		[]sqlparsercontract.ColumnValue{{ColName: "uid"}, {ColName: "cid"}},
		&sqlparsercontract.PrimaryKeyValue{ColName: "id"}, true)
	if err != nil {
		t.Fatalf("add columns: %v", err)
	}
	// params order: [name, age, uid, cid, id]
	if _, err := svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    insertSQL,
		Params: []interface{}{"alice", 18, "u1", "c1", int64(1)},
	}); err != nil {
		t.Fatalf("execute insert: %v", err)
	}
	if !existing["uid"] {
		// existing map only reports columns originally present; uid was not present
	}

	// SELECT with filter
	selectSQL, err := parser.ParseAndModifySQL("SELECT name, age FROM users WHERE name ILIKE ?", mapping)
	if err != nil {
		t.Fatalf("parse select: %v", err)
	}
	selectSQL, err = parser.AppendSQLFilter(selectSQL, sqlparsercontract.SQLFilterOpAnd, "uid = 'u1'")
	if err != nil {
		t.Fatalf("append filter: %v", err)
	}
	resp, err := svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{
		SQL:    selectSQL,
		Params: []interface{}{"%ali%"}, // placeholder originally before appended literal filter
	})
	if err != nil {
		t.Fatalf("execute select: %v", err)
	}
	if len(resp.ResultSet.Rows) != 1 {
		t.Fatalf("expected 1 row, got %+v", resp.ResultSet.Rows)
	}
	if resp.ResultSet.Rows[0]["f_1"] != "alice" {
		t.Fatalf("unexpected select row: %+v", resp.ResultSet.Rows[0])
	}

	// UPDATE with appended filter
	updateSQL, err := parser.ParseAndModifySQL("UPDATE users SET age = age + 1", mapping)
	if err != nil {
		t.Fatalf("parse update: %v", err)
	}
	updateSQL, err = parser.AppendSQLFilter(updateSQL, sqlparsercontract.SQLFilterOpAnd, "uid = 'u1'")
	if err != nil {
		t.Fatalf("append update filter: %v", err)
	}
	if _, err := svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{SQL: updateSQL}); err != nil {
		t.Fatalf("execute update: %v", err)
	}

	// SELECT with AddSelectFieldsToSelectSQL
	selectSQL2, err := parser.AddSelectFieldsToSelectSQL("SELECT name FROM users WHERE age >= 19", []string{"id"})
	if err != nil {
		t.Fatalf("add select fields: %v", err)
	}
	selectSQL2, err = parser.ParseAndModifySQL(selectSQL2, mapping)
	if err != nil {
		t.Fatalf("remap select: %v", err)
	}
	resp, err = svc.ExecuteSQL(ctx, &rdb.ExecuteSQLRequest{SQL: selectSQL2})
	if err != nil {
		t.Fatalf("execute select with extra fields: %v", err)
	}
	if len(resp.ResultSet.Rows) != 1 || resp.ResultSet.Rows[0]["f_1"] != "alice" || resp.ResultSet.Rows[0]["id"] != int64(1) {
		t.Fatalf("unexpected rows: %+v", resp.ResultSet.Rows)
	}
}
