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
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/idgen"
	"github.com/coze-dev/coze-studio/backend/infra/rdb"
	"github.com/coze-dev/coze-studio/backend/infra/rdb/entity"
	"github.com/coze-dev/coze-studio/backend/infra/sqlparser"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
)

type postgresService struct {
	db        *gorm.DB
	generator idgen.IDGenerator
}

// NewPostgresService creates a PostgreSQL implementation of rdb.RDB.
func NewPostgresService(db *gorm.DB, generator idgen.IDGenerator) rdb.RDB {
	return &postgresService{db: db, generator: generator}
}

func pgQuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// pgPhysicalIndexName builds a schema-unique PostgreSQL index name for a table
// index. Unlike MySQL (where index names are scoped to a table), index names in
// PostgreSQL are unique per schema, so logical index names such as "idx_uid"
// must be prefixed with the physical table name.
func pgPhysicalIndexName(tableName, idxName string, columns []string) string {
	logical := idxName
	if logical == "" {
		logical = strings.Join(columns, "_")
	}
	physical := "idx_" + tableName + "_" + logical
	if len(physical) <= 63 {
		return physical
	}
	sum := sha256.Sum256([]byte(tableName + "\x00" + logical))
	suffix := hex.EncodeToString(sum[:6])
	maxPrefix := 63 - 1 - len(suffix)
	if maxPrefix < 1 {
		maxPrefix = 1
	}
	if len(physical) > maxPrefix {
		physical = physical[:maxPrefix]
	}
	return physical + "_" + suffix
}

// pgLogicalIndexName reverses pgPhysicalIndexName for indexes owned by tableName.
func pgLogicalIndexName(tableName, physical string) string {
	prefix := "idx_" + tableName + "_"
	if strings.HasPrefix(physical, prefix) {
		return strings.TrimPrefix(physical, prefix)
	}
	return physical
}

func pgQuoteColumns(cols []string) string {
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = pgQuoteIdent(c)
	}
	return strings.Join(quoted, ", ")
}

func pgColumnType(col *entity.Column) string {
	var typ string
	switch strings.ToUpper(string(col.DataType)) {
	case "INT", "INTEGER", "INT4":
		typ = "INTEGER"
	case "BIGINT", "INT8":
		typ = "BIGINT"
	case "SMALLINT", "INT2":
		typ = "SMALLINT"
	case "VARCHAR", "CHARACTER VARYING":
		if col.Length != nil {
			typ = fmt.Sprintf("VARCHAR(%d)", *col.Length)
		} else {
			typ = "VARCHAR(255)"
		}
	case "TEXT", "LONGTEXT", "MEDIUMTEXT", "TINYTEXT":
		typ = "TEXT"
	case "BOOLEAN", "BOOL", "TINYINT":
		typ = "BOOLEAN"
	case "JSON", "JSONB":
		typ = "JSONB"
	case "TIMESTAMP", "TIMESTAMPTZ", "DATETIME":
		typ = "TIMESTAMPTZ"
	case "FLOAT", "REAL":
		typ = "REAL"
	case "DOUBLE", "DOUBLE PRECISION":
		typ = "DOUBLE PRECISION"
	case "DECIMAL", "NUMERIC":
		typ = "NUMERIC"
	default:
		typ = string(col.DataType)
		if col.Length != nil && strings.EqualFold(typ, "varchar") {
			typ = fmt.Sprintf("VARCHAR(%d)", *col.Length)
		}
	}
	return typ
}

func pgIsNumericType(dt entity.DataType) bool {
	switch strings.ToUpper(string(dt)) {
	case "INT", "INTEGER", "BIGINT", "SMALLINT", "TINYINT", "FLOAT", "DOUBLE", "DECIMAL", "NUMERIC", "REAL":
		return true
	}
	return false
}

func pgIsNumberLiteral(s string) bool {
	if s == "" {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func pgDefaultExpression(col *entity.Column) string {
	if col.DefaultValue == nil {
		return ""
	}
	v := strings.TrimSpace(*col.DefaultValue)
	if v == "" {
		return "''"
	}
	upper := strings.ToUpper(v)
	if upper == "NULL" {
		return "NULL"
	}
	if upper == "TRUE" || upper == "FALSE" {
		return upper
	}
	if strings.HasPrefix(upper, "CURRENT_") || strings.HasPrefix(upper, "LOCALTIMESTAMP") || strings.HasPrefix(upper, "LOCALTIME") {
		return v
	}
	if strings.HasPrefix(upper, "NOW(") || strings.HasPrefix(upper, "EXTRACT(") || strings.HasPrefix(upper, "DATE_TRUNC(") {
		return v
	}
	switch strings.ToUpper(string(col.DataType)) {
	case "BOOLEAN", "BOOL", "TINYINT":
		if v == "0" || strings.EqualFold(v, "false") {
			return "FALSE"
		}
		if v == "1" || strings.EqualFold(v, "true") {
			return "TRUE"
		}
	}
	if strings.EqualFold(string(col.DataType), string(entity.TypeTimestamp)) && pgIsNumberLiteral(v) {
		return v
	}
	if pgIsNumericType(col.DataType) && pgIsNumberLiteral(v) {
		return v
	}
	return "'" + escapeString(v) + "'"
}

func pgColumnDef(col *entity.Column) string {
	def := fmt.Sprintf("%s %s", pgQuoteIdent(col.Name), pgColumnType(col))
	if col.NotNull {
		def += " NOT NULL"
	}
	if col.AutoIncrement {
		def += " GENERATED BY DEFAULT AS IDENTITY"
	} else if expr := pgDefaultExpression(col); expr != "" {
		def += " DEFAULT " + expr
	}
	return def
}

// CreateTable create table
func (p *postgresService) CreateTable(ctx context.Context, req *rdb.CreateTableRequest) (*rdb.CreateTableResponse, error) {
	if req == nil || req.Table == nil {
		return nil, fmt.Errorf("invalid request")
	}

	defs := make([]string, 0, len(req.Table.Columns)+len(req.Table.Indexes))
	type commentStmt struct {
		column  string
		comment string
	}
	columnComments := make([]commentStmt, 0)
	for _, col := range req.Table.Columns {
		if !isValidIdentifier(col.Name) {
			return nil, fmt.Errorf("invalid column name format: %s", col.Name)
		}
		defs = append(defs, pgColumnDef(col))
		if col.Comment != nil && *col.Comment != "" {
			columnComments = append(columnComments, commentStmt{column: col.Name, comment: *col.Comment})
		}
	}

	postIndexes := make([]*entity.Index, 0)
	for _, idx := range req.Table.Indexes {
		if idx.Name != "" && !isValidIdentifier(idx.Name) {
			return nil, fmt.Errorf("invalid index name format: %s", idx.Name)
		}
		for _, col := range idx.Columns {
			if !isValidIdentifier(col) {
				return nil, fmt.Errorf("invalid column name in index: %s", col)
			}
		}
		switch idx.Type {
		case entity.PrimaryKey:
			defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", pgQuoteColumns(idx.Columns)))
		case entity.UniqueKey:
			constraintName := pgPhysicalIndexName(req.Table.Name, idx.Name, idx.Columns)
			defs = append(defs, fmt.Sprintf("CONSTRAINT %s UNIQUE (%s)", pgQuoteIdent(constraintName), pgQuoteColumns(idx.Columns)))
		default:
			postIndexes = append(postIndexes, idx)
		}
	}

	tableName := req.Table.Name
	if tableName == "" {
		genName, err := p.genTableName(ctx)
		if err != nil {
			return nil, err
		}
		tableName = genName
	}
	if !isValidIdentifier(tableName) {
		return nil, fmt.Errorf("invalid table name format: %s", tableName)
	}

	createSQL := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n  %s\n)",
		pgQuoteIdent(tableName), strings.Join(defs, ",\n  "))
	logs.CtxInfof(ctx, "[CreateTable] execute sql is %s, req is %v", createSQL, req)

	db := p.db.WithContext(ctx)
	if err := db.Exec(createSQL).Error; err != nil {
		return nil, fmt.Errorf("failed to create table: %v", err)
	}

	if req.Table.Options != nil && req.Table.Options.Comment != nil && *req.Table.Options.Comment != "" {
		stmt := fmt.Sprintf("COMMENT ON TABLE %s IS '%s'", pgQuoteIdent(tableName), escapeString(*req.Table.Options.Comment))
		if err := db.Exec(stmt).Error; err != nil {
			return nil, fmt.Errorf("failed to comment table: %v", err)
		}
	}
	for _, cs := range columnComments {
		stmt := fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'", pgQuoteIdent(tableName), pgQuoteIdent(cs.column), escapeString(cs.comment))
		if err := db.Exec(stmt).Error; err != nil {
			return nil, fmt.Errorf("failed to comment column: %v", err)
		}
	}
	for _, idx := range postIndexes {
		idxName := pgPhysicalIndexName(tableName, idx.Name, idx.Columns)
		idxSQL := fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
			pgQuoteIdent(idxName), pgQuoteIdent(tableName), pgQuoteColumns(idx.Columns))
		if err := db.Exec(idxSQL).Error; err != nil {
			return nil, fmt.Errorf("failed to create index: %v", err)
		}
	}
	if req.Table.Options != nil && req.Table.Options.AutoIncrement != nil && *req.Table.Options.AutoIncrement > 0 {
		for _, col := range req.Table.Columns {
			if col.AutoIncrement {
				stmt := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s RESTART WITH %d",
					pgQuoteIdent(tableName), pgQuoteIdent(col.Name), *req.Table.Options.AutoIncrement)
				if err := db.Exec(stmt).Error; err != nil {
					return nil, fmt.Errorf("failed to set identity start: %v", err)
				}
				break
			}
		}
	}

	resTable := req.Table
	resTable.Name = tableName
	return &rdb.CreateTableResponse{Table: resTable}, nil
}

// AlterTable alter table
func (p *postgresService) AlterTable(ctx context.Context, req *rdb.AlterTableRequest) (*rdb.AlterTableResponse, error) {
	if req == nil || len(req.Operations) == 0 {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	tableIdent := pgQuoteIdent(req.TableName)
	stmts := make([]string, 0, len(req.Operations)*2)

	for _, op := range req.Operations {
		switch op.Action {
		case entity.AddColumn:
			if op.Column == nil {
				return nil, fmt.Errorf("column is required for ADD COLUMN operation")
			}
			if !isValidIdentifier(op.Column.Name) {
				return nil, fmt.Errorf("invalid column name format: %s", op.Column.Name)
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", tableIdent, pgColumnDef(op.Column)))
			if op.Column.Comment != nil && *op.Column.Comment != "" {
				stmts = append(stmts, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'",
					tableIdent, pgQuoteIdent(op.Column.Name), escapeString(*op.Column.Comment)))
			}
		case entity.DropColumn:
			if op.Column == nil {
				return nil, fmt.Errorf("column is required for DROP COLUMN operation")
			}
			if !isValidIdentifier(op.Column.Name) {
				return nil, fmt.Errorf("invalid column name format: %s", op.Column.Name)
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", tableIdent, pgQuoteIdent(op.Column.Name)))
		case entity.ModifyColumn:
			if op.Column == nil {
				return nil, fmt.Errorf("column is required for MODIFY COLUMN operation")
			}
			if !isValidIdentifier(op.Column.Name) {
				return nil, fmt.Errorf("invalid column name format: %s", op.Column.Name)
			}
			colIdent := pgQuoteIdent(op.Column.Name)
			typ := pgColumnType(op.Column)
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s", tableIdent, colIdent, typ, colIdent, typ))
			if op.Column.NotNull {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", tableIdent, colIdent))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", tableIdent, colIdent))
			}
			if expr := pgDefaultExpression(op.Column); expr != "" {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s", tableIdent, colIdent, expr))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", tableIdent, colIdent))
			}
			if op.Column.Comment != nil {
				stmts = append(stmts, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'", tableIdent, colIdent, escapeString(*op.Column.Comment)))
			} else {
				stmts = append(stmts, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS NULL", tableIdent, colIdent))
			}
		case entity.RenameColumn:
			if op.Column == nil || op.OldName == nil {
				return nil, fmt.Errorf("column and old name are required for RENAME COLUMN operation")
			}
			if !isValidIdentifier(*op.OldName) || !isValidIdentifier(op.Column.Name) {
				return nil, fmt.Errorf("invalid column name format")
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s",
				tableIdent, pgQuoteIdent(*op.OldName), pgQuoteIdent(op.Column.Name)))
		case entity.AddIndex:
			if op.Index == nil {
				return nil, fmt.Errorf("index is required for ADD INDEX operation")
			}
			for _, col := range op.Index.Columns {
				if !isValidIdentifier(col) {
					return nil, fmt.Errorf("invalid column name in index: %s", col)
				}
			}
			switch op.Index.Type {
			case entity.PrimaryKey:
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)", tableIdent, pgQuoteColumns(op.Index.Columns)))
			case entity.UniqueKey:
				idxName := pgPhysicalIndexName(req.TableName, op.Index.Name, op.Index.Columns)
				if !isValidIdentifier(idxName) {
					return nil, fmt.Errorf("invalid index name format: %s", idxName)
				}
				stmts = append(stmts, fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s (%s)",
					pgQuoteIdent(idxName), tableIdent, pgQuoteColumns(op.Index.Columns)))
			default:
				idxName := pgPhysicalIndexName(req.TableName, op.Index.Name, op.Index.Columns)
				if !isValidIdentifier(idxName) {
					return nil, fmt.Errorf("invalid index name format: %s", idxName)
				}
				stmts = append(stmts, fmt.Sprintf("CREATE INDEX IF NOT EXISTS %s ON %s (%s)",
					pgQuoteIdent(idxName), tableIdent, pgQuoteColumns(op.Index.Columns)))
			}
		}
	}

	db := p.db.WithContext(ctx)
	for _, stmt := range stmts {
		logs.CtxInfof(ctx, "[AlterTable] execute sql is %s", stmt)
		if err := db.Exec(stmt).Error; err != nil {
			return nil, fmt.Errorf("failed to alter table: %v", err)
		}
	}

	table, err := p.getTableInfo(ctx, req.TableName)
	if err != nil {
		return nil, fmt.Errorf("failed to get table info: %v", err)
	}
	return &rdb.AlterTableResponse{Table: table}, nil
}

// DropTable drop table
func (p *postgresService) DropTable(ctx context.Context, req *rdb.DropTableRequest) (*rdb.DropTableResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	dropSQL := "DROP TABLE"
	if req.IfExists {
		dropSQL += " IF EXISTS"
	}
	dropSQL += " " + pgQuoteIdent(req.TableName)
	logs.CtxInfof(ctx, "[DropTable] execute sql is %s, req is %v", dropSQL, req)
	if err := p.db.WithContext(ctx).Exec(dropSQL).Error; err != nil {
		return nil, fmt.Errorf("failed to drop table: %v", err)
	}
	return &rdb.DropTableResponse{Success: true}, nil
}

// GetTable get table schema info
func (p *postgresService) GetTable(ctx context.Context, req *rdb.GetTableRequest) (*rdb.GetTableResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	table, err := p.getTableInfo(ctx, req.TableName)
	if err != nil {
		return nil, err
	}
	return &rdb.GetTableResponse{Table: table}, nil
}

// InsertData insert data
func (p *postgresService) InsertData(ctx context.Context, req *rdb.InsertDataRequest) (*rdb.InsertDataResponse, error) {
	if req == nil || len(req.Data) == 0 {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}

	fieldSet := make(map[string]struct{})
	for _, row := range req.Data {
		for field := range row {
			fieldSet[field] = struct{}{}
		}
	}
	fields := make([]string, 0, len(fieldSet))
	for field := range fieldSet {
		if !isValidIdentifier(field) {
			return nil, fmt.Errorf("invalid column name format: %s", field)
		}
		fields = append(fields, field)
	}
	sort.Strings(fields)
	if len(fields) == 0 {
		return nil, fmt.Errorf("invalid request: empty fields")
	}

	const maxParams = 65535
	batchSize := maxParams / len(fields)
	if batchSize > 1000 {
		batchSize = 1000
	}
	if batchSize < 1 {
		batchSize = 1
	}

	quotedFields := pgQuoteColumns(fields)
	var totalAffected int64
	for i := 0; i < len(req.Data); i += batchSize {
		end := i + batchSize
		if end > len(req.Data) {
			end = len(req.Data)
		}
		currentBatch := req.Data[i:end]
		placeholderGroups := make([]string, 0, len(currentBatch))
		values := make([]interface{}, 0, len(currentBatch)*len(fields))
		for _, row := range currentBatch {
			placeholders := make([]string, len(fields))
			for j := range placeholders {
				placeholders[j] = "?"
			}
			placeholderGroups = append(placeholderGroups, "("+strings.Join(placeholders, ",")+")")
			for _, field := range fields {
				values = append(values, row[field])
			}
		}
		insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s",
			pgQuoteIdent(req.TableName), quotedFields, strings.Join(placeholderGroups, ","))
		logs.CtxInfof(ctx, "[InsertData] execute sql is %s, value is %v in batch %d", insertSQL, values, i)
		result := p.db.WithContext(ctx).Exec(insertSQL, values...)
		if result.Error != nil {
			return nil, result.Error
		}
		totalAffected += result.RowsAffected
	}
	return &rdb.InsertDataResponse{AffectedRows: totalAffected}, nil
}

// UpdateData Update data
func (p *postgresService) UpdateData(ctx context.Context, req *rdb.UpdateDataRequest) (*rdb.UpdateDataResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	if len(req.Data) == 0 {
		return &rdb.UpdateDataResponse{AffectedRows: 0}, nil
	}
	keys := make([]string, 0, len(req.Data))
	for field := range req.Data {
		if !isValidIdentifier(field) {
			return nil, fmt.Errorf("invalid column name format: %s", field)
		}
		keys = append(keys, field)
	}
	sort.Strings(keys)
	setClauses := make([]string, 0, len(keys))
	values := make([]interface{}, 0, len(keys))
	for _, field := range keys {
		setClauses = append(setClauses, fmt.Sprintf("%s = ?", pgQuoteIdent(field)))
		values = append(values, req.Data[field])
	}

	whereClause, whereValues, err := p.buildWhereClause(req.Where)
	if err != nil {
		return nil, fmt.Errorf("failed to build where clause: %v", err)
	}
	values = append(values, whereValues...)

	var updateSQL string
	if req.Limit != nil && *req.Limit > 0 {
		updateSQL = fmt.Sprintf("UPDATE %s SET %s WHERE ctid IN (SELECT ctid FROM %s%s LIMIT %d)",
			pgQuoteIdent(req.TableName), strings.Join(setClauses, ", "), pgQuoteIdent(req.TableName), whereClause, *req.Limit)
	} else {
		updateSQL = fmt.Sprintf("UPDATE %s SET %s%s",
			pgQuoteIdent(req.TableName), strings.Join(setClauses, ", "), whereClause)
	}
	logs.CtxInfof(ctx, "[UpdateData] execute sql is %s, value is %v, req is %v", updateSQL, values, req)
	result := p.db.WithContext(ctx).Exec(updateSQL, values...)
	if result.Error != nil {
		return nil, result.Error
	}
	return &rdb.UpdateDataResponse{AffectedRows: result.RowsAffected}, nil
}

// DeleteData delete data
func (p *postgresService) DeleteData(ctx context.Context, req *rdb.DeleteDataRequest) (*rdb.DeleteDataResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	whereClause, whereValues, err := p.buildWhereClause(req.Where)
	if err != nil {
		return nil, fmt.Errorf("failed to build where clause: %v", err)
	}
	var deleteSQL string
	if req.Limit != nil && *req.Limit > 0 {
		deleteSQL = fmt.Sprintf("DELETE FROM %s WHERE ctid IN (SELECT ctid FROM %s%s LIMIT %d)",
			pgQuoteIdent(req.TableName), pgQuoteIdent(req.TableName), whereClause, *req.Limit)
	} else {
		deleteSQL = fmt.Sprintf("DELETE FROM %s%s", pgQuoteIdent(req.TableName), whereClause)
	}
	logs.CtxInfof(ctx, "[DeleteData] execute sql is %s, value is %v, req is %v", deleteSQL, whereValues, req)
	result := p.db.WithContext(ctx).Exec(deleteSQL, whereValues...)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to delete data: %v", result.Error)
	}
	return &rdb.DeleteDataResponse{AffectedRows: result.RowsAffected}, nil
}

func pgQuoteField(field string) string {
	if field == "*" {
		return "*"
	}
	if isValidIdentifier(field) {
		return pgQuoteIdent(field)
	}
	return field
}

// SelectData select data
func (p *postgresService) SelectData(ctx context.Context, req *rdb.SelectDataRequest) (*rdb.SelectDataResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	fields := "*"
	if len(req.Fields) > 0 {
		quoted := make([]string, len(req.Fields))
		for i, f := range req.Fields {
			quoted[i] = pgQuoteField(f)
		}
		fields = strings.Join(quoted, ", ")
	}
	whereClause := ""
	whereValues := make([]interface{}, 0)
	if req.Where != nil {
		clause, values, err := p.buildWhereClause(req.Where)
		if err != nil {
			return nil, fmt.Errorf("failed to build where clause: %v", err)
		}
		whereClause = clause
		whereValues = values
	}
	orderByClause := ""
	if len(req.OrderBy) > 0 {
		orders := make([]string, len(req.OrderBy))
		for i, order := range req.OrderBy {
			orders[i] = fmt.Sprintf("%s %s", pgQuoteField(order.Field), order.Direction)
		}
		orderByClause = " ORDER BY " + strings.Join(orders, ", ")
	}
	limitClause := ""
	if req.Limit != nil {
		limitClause = fmt.Sprintf(" LIMIT %d", *req.Limit)
		if req.Offset != nil {
			limitClause += fmt.Sprintf(" OFFSET %d", *req.Offset)
		}
	} else if req.Offset != nil {
		limitClause = fmt.Sprintf(" LIMIT ALL OFFSET %d", *req.Offset)
	}

	selectSQL := fmt.Sprintf("SELECT %s FROM %s%s%s%s",
		fields, pgQuoteIdent(req.TableName), whereClause, orderByClause, limitClause)
	logs.CtxInfof(ctx, "[SelectData] execute sql is %s, value is %v, req is %v", selectSQL, whereValues, req)

	rows, err := p.db.WithContext(ctx).Raw(selectSQL, whereValues...).Rows()
	if err != nil {
		return nil, fmt.Errorf("failed to execute select: %v", err)
	}
	defer rows.Close()
	resultSet, err := scanRowsIntoResultSet(rows)
	if err != nil {
		return nil, err
	}

	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM %s%s", pgQuoteIdent(req.TableName), whereClause)
	var total int64
	if err := p.db.WithContext(ctx).Raw(countSQL, whereValues...).Scan(&total).Error; err != nil {
		return nil, fmt.Errorf("failed to get total count: %v", err)
	}
	return &rdb.SelectDataResponse{ResultSet: resultSet, Total: total}, nil
}

// UpsertData upsert data
func (p *postgresService) UpsertData(ctx context.Context, req *rdb.UpsertDataRequest) (*rdb.UpsertDataResponse, error) {
	if req == nil || len(req.Data) == 0 {
		return nil, fmt.Errorf("invalid request: empty data")
	}
	if !isValidIdentifier(req.TableName) {
		return nil, fmt.Errorf("invalid table name format: %s", req.TableName)
	}
	keys := req.Keys
	if len(keys) == 0 {
		primaryKeys, err := p.getTablePrimaryKeys(ctx, req.TableName)
		if err != nil {
			return nil, fmt.Errorf("failed to get primary keys: %v", err)
		}
		if len(primaryKeys) == 0 {
			return nil, fmt.Errorf("table %s has no primary key, keys are required for upsert operation", req.TableName)
		}
		keys = primaryKeys
	}
	for _, key := range keys {
		if !isValidIdentifier(key) {
			return nil, fmt.Errorf("invalid key column name format: %s", key)
		}
	}

	fieldSet := make(map[string]struct{})
	for _, row := range req.Data {
		for field := range row {
			fieldSet[field] = struct{}{}
		}
	}
	fields := make([]string, 0, len(fieldSet))
	for field := range fieldSet {
		if !isValidIdentifier(field) {
			return nil, fmt.Errorf("invalid column name format: %s", field)
		}
		fields = append(fields, field)
	}
	sort.Strings(fields)
	if len(fields) == 0 {
		return nil, fmt.Errorf("invalid request: empty fields")
	}
	fieldPresent := make(map[string]bool, len(fields))
	for _, f := range fields {
		fieldPresent[f] = true
	}
	for _, key := range keys {
		if !fieldPresent[key] {
			return nil, fmt.Errorf("key column %s is not present in data", key)
		}
	}
	keySet := make(map[string]bool, len(keys))
	for _, k := range keys {
		keySet[k] = true
	}
	updateClauses := make([]string, 0, len(fields))
	for _, field := range fields {
		if keySet[field] {
			continue
		}
		updateClauses = append(updateClauses, fmt.Sprintf("%s = EXCLUDED.%s", pgQuoteIdent(field), pgQuoteIdent(field)))
	}
	conflictClause := fmt.Sprintf("ON CONFLICT (%s) DO NOTHING", pgQuoteColumns(keys))
	if len(updateClauses) > 0 {
		conflictClause = fmt.Sprintf("ON CONFLICT (%s) DO UPDATE SET %s", pgQuoteColumns(keys), strings.Join(updateClauses, ", "))
	}

	const maxParams = 65535
	batchSize := maxParams / len(fields)
	if batchSize > 1000 {
		batchSize = 1000
	}
	if batchSize < 1 {
		batchSize = 1
	}

	var totalAffected, totalInserted, totalUpdated int64
	for i := 0; i < len(req.Data); i += batchSize {
		end := i + batchSize
		if end > len(req.Data) {
			end = len(req.Data)
		}
		currentBatch := req.Data[i:end]
		placeholderGroups := make([]string, 0, len(currentBatch))
		values := make([]interface{}, 0, len(currentBatch)*len(fields))
		for _, row := range currentBatch {
			placeholders := make([]string, len(fields))
			for j := range placeholders {
				placeholders[j] = "?"
			}
			placeholderGroups = append(placeholderGroups, "("+strings.Join(placeholders, ",")+")")
			for _, field := range fields {
				values = append(values, row[field])
			}
		}
		upsertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s %s RETURNING (xmax = 0)",
			pgQuoteIdent(req.TableName), pgQuoteColumns(fields), strings.Join(placeholderGroups, ","), conflictClause)
		logs.CtxInfof(ctx, "[UpsertData] execute sql is %s, value is %v, batch is %d", upsertSQL, values, i)

		rows, err := p.db.WithContext(ctx).Raw(upsertSQL, values...).Rows()
		if err != nil {
			return nil, fmt.Errorf("failed to upsert data: %v", err)
		}
		batchAffected, batchInserted := int64(0), int64(0)
		for rows.Next() {
			var inserted bool
			if err := rows.Scan(&inserted); err != nil {
				rows.Close()
				return nil, fmt.Errorf("failed to scan upsert result: %v", err)
			}
			batchAffected++
			if inserted {
				batchInserted++
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to read upsert result: %v", err)
		}
		rows.Close()
		totalAffected += batchAffected
		totalInserted += batchInserted
		totalUpdated += batchAffected - batchInserted
	}

	return &rdb.UpsertDataResponse{
		AffectedRows:  totalAffected,
		InsertedRows:  totalInserted,
		UpdatedRows:   totalUpdated,
		UnchangedRows: int64(len(req.Data)) - totalAffected,
	}, nil
}

func (p *postgresService) getTablePrimaryKeys(ctx context.Context, tableName string) ([]string, error) {
	query := `
		SELECT a.attname
		FROM pg_index i
		JOIN pg_class t ON t.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN LATERAL generate_subscripts(i.indkey, 1) AS k(ord) ON true
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = i.indkey[k.ord]
		WHERE n.nspname = current_schema()
		  AND t.relname = ?
		  AND i.indisprimary
		  AND k.ord < i.indnkeyatts
		ORDER BY k.ord
	`
	rows, err := p.db.WithContext(ctx).Raw(query, tableName).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	primaryKeys := make([]string, 0)
	for rows.Next() {
		var columnName string
		if err := rows.Scan(&columnName); err != nil {
			return nil, err
		}
		primaryKeys = append(primaryKeys, columnName)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return primaryKeys, nil
}

// ExecuteSQL Execute SQL
func (p *postgresService) ExecuteSQL(ctx context.Context, req *rdb.ExecuteSQLRequest) (*rdb.ExecuteSQLResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("invalid request")
	}
	logs.CtxInfof(ctx, "[ExecuteSQL] req is %v", req)

	var processedSQL string
	var processedParams []interface{}
	if req.SQLType == entity.SQLType_Raw {
		processedSQL = req.SQL
		processedParams = nil
	} else {
		normalizedSQL, normalizedParams, err := normalizePGPlaceholders(req.SQL, req.Params)
		if err != nil {
			return nil, fmt.Errorf("failed to process parameters: %v", err)
		}
		processedSQL, processedParams, err = p.processSliceParams(normalizedSQL, normalizedParams)
		if err != nil {
			return nil, fmt.Errorf("failed to process parameters: %v", err)
		}
	}

	operation, err := sqlparser.New().GetSQLOperation(processedSQL)
	if err != nil {
		return nil, err
	}

	if operation != sqlparser.OperationTypeSelect {
		result := p.db.WithContext(ctx).Exec(processedSQL, processedParams...)
		if result.Error != nil {
			return nil, fmt.Errorf("failed to execute SQL: %v", result.Error)
		}
		return &rdb.ExecuteSQLResponse{
			ResultSet: &entity.ResultSet{
				Columns:      []string{},
				Rows:         []map[string]interface{}{},
				AffectedRows: result.RowsAffected,
			},
		}, nil
	}

	rows, err := p.db.WithContext(ctx).Raw(processedSQL, processedParams...).Rows()
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL: %v", err)
	}
	defer rows.Close()
	resultSet, err := scanRowsIntoResultSet(rows)
	if err != nil {
		return nil, err
	}
	return &rdb.ExecuteSQLResponse{ResultSet: resultSet}, nil
}

func scanRowsIntoResultSet(rows *sql.Rows) (*entity.ResultSet, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %v", err)
	}
	resultSet := &entity.ResultSet{
		Columns: columns,
		Rows:    make([]map[string]interface{}, 0),
	}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %v", err)
		}
		rowData := make(map[string]interface{}, len(columns))
		for i, col := range columns {
			rowData[col] = values[i]
		}
		resultSet.Rows = append(resultSet.Rows, rowData)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error while reading rows: %v", err)
	}
	return resultSet, nil
}

// normalizePGPlaceholders converts "$N" placeholders (outside literals/comments)
// into "?" placeholders and reorders params accordingly.
func normalizePGPlaceholders(sqlText string, params []interface{}) (string, []interface{}, error) {
	if !strings.Contains(sqlText, "$") {
		return sqlText, params, nil
	}
	var b strings.Builder
	b.Grow(len(sqlText))
	ordered := make([]interface{}, 0, len(params))
	seq := 0
	found := false
	i, n := 0, len(sqlText)
	appendDollar := func(start int) (int, error) {
		j := start + 1
		for j < n && sqlText[j] >= '0' && sqlText[j] <= '9' {
			j++
		}
		if j == start+1 {
			b.WriteByte('$')
			return start + 1, nil
		}
		idx, err := strconv.Atoi(sqlText[start+1 : j])
		if err != nil || idx < 1 {
			return 0, fmt.Errorf("invalid placeholder $%s", sqlText[start+1:j])
		}
		if idx > len(params) {
			return 0, fmt.Errorf("placeholder $%d is out of range of params", idx)
		}
		found = true
		b.WriteByte('?')
		ordered = append(ordered, params[idx-1])
		return j, nil
	}
	for i < n {
		c := sqlText[i]
		switch {
		case c == '\'':
			start := i
			i++
			for i < n {
				if sqlText[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sqlText[i] == '\'' {
					if i+1 < n && sqlText[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
		case c == '"':
			start := i
			i++
			for i < n {
				if sqlText[i] == '"' {
					if i+1 < n && sqlText[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
		case c == '-' && i+1 < n && sqlText[i+1] == '-':
			start := i
			i += 2
			for i < n && sqlText[i] != '\n' {
				i++
			}
			b.WriteString(sqlText[start:i])
		case c == '/' && i+1 < n && sqlText[i+1] == '*':
			start := i
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if sqlText[i] == '/' && i+1 < n && sqlText[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if sqlText[i] == '*' && i+1 < n && sqlText[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			b.WriteString(sqlText[start:i])
		case c == '$':
			next, err := appendDollar(i)
			if err != nil {
				return "", nil, err
			}
			i = next
		case c == '?':
			b.WriteByte('?')
			if seq < len(params) {
				ordered = append(ordered, params[seq])
				seq++
			}
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	if !found && seq == 0 {
		return sqlText, params, nil
	}
	return b.String(), ordered, nil
}

func (p *postgresService) processSliceParams(sqlText string, params []interface{}) (string, []interface{}, error) {
	if len(params) == 0 {
		return sqlText, params, nil
	}
	processedParams := make([]interface{}, 0, len(params))
	paramIndex := 0
	var b strings.Builder
	b.Grow(len(sqlText) + 16)
	lastPos := 0
	for i := 0; i < len(sqlText); i++ {
		if sqlText[i] == '?' && paramIndex < len(params) {
			b.WriteString(sqlText[lastPos:i])
			lastPos = i + 1
			param := params[paramIndex]
			paramIndex++
			if p.isSlice(param) {
				sliceValues, err := p.getSliceValues(param)
				if err != nil {
					return "", nil, err
				}
				if len(sliceValues) == 0 {
					b.WriteString("(NULL)")
				} else {
					placeholders := make([]string, len(sliceValues))
					for j := range placeholders {
						placeholders[j] = "?"
					}
					b.WriteString("(" + strings.Join(placeholders, ", ") + ")")
					processedParams = append(processedParams, sliceValues...)
				}
			} else {
				b.WriteByte('?')
				processedParams = append(processedParams, param)
			}
		}
	}
	b.WriteString(sqlText[lastPos:])
	return b.String(), processedParams, nil
}

func (p *postgresService) isSlice(param interface{}) bool {
	if param == nil {
		return false
	}
	rv := reflect.ValueOf(param)
	return rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() != reflect.Uint8
}

func (p *postgresService) getSliceValues(param interface{}) ([]interface{}, error) {
	rv := reflect.ValueOf(param)
	if rv.Kind() != reflect.Slice {
		return nil, fmt.Errorf("parameter is not a slice")
	}
	length := rv.Len()
	values := make([]interface{}, length)
	for i := 0; i < length; i++ {
		values[i] = rv.Index(i).Interface()
	}
	return values, nil
}

func (p *postgresService) genTableName(ctx context.Context) (string, error) {
	id, err := p.generator.GenID(ctx)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("table_%d", id), nil
}

func (p *postgresService) getTableInfo(ctx context.Context, tableName string) (*entity.Table, error) {
	db := p.db.WithContext(ctx)
	tableSQL := `
		SELECT c.relname, COALESCE(obj_description(c.oid, 'pg_class'), '')
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema()
		  AND c.relname = ?
		  AND c.relkind IN ('r', 'p')
	`
	var (
		name         string
		tableComment string
	)
	if err := db.Raw(tableSQL, tableName).Row().Scan(&name, &tableComment); err != nil {
		return nil, err
	}

	columnsSQL := `
		SELECT
			a.attname,
			format_type(a.atttypid, a.atttypmod) AS col_type,
			a.attnotnull,
			pg_get_expr(ad.adbin, ad.adrelid) AS col_default,
			a.attidentity,
			col_description(a.attrelid, a.attnum) AS col_comment
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
		WHERE n.nspname = current_schema()
		  AND c.relname = ?
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		ORDER BY a.attnum
	`
	rows, err := db.Raw(columnsSQL, tableName).Rows()
	if err != nil {
		return nil, err
	}
	columns := make([]*entity.Column, 0)
	for rows.Next() {
		var (
			colName    string
			colType    string
			notNull    bool
			colDefault sql.NullString
			identity   string
			colComment sql.NullString
		)
		if err := rows.Scan(&colName, &colType, &notNull, &colDefault, &identity, &colComment); err != nil {
			rows.Close()
			return nil, err
		}
		dataType, length := pgParseDataType(colType)
		col := &entity.Column{
			Name:          colName,
			DataType:      dataType,
			Length:        length,
			NotNull:       notNull,
			AutoIncrement: identity == "a" || identity == "d",
		}
		if colDefault.Valid && !col.AutoIncrement {
			v := normalizePGDefault(colDefault.String)
			col.DefaultValue = &v
		}
		if colComment.Valid {
			c := colComment.String
			col.Comment = &c
		}
		columns = append(columns, col)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	indexesSQL := `
		SELECT
			ic.relname AS index_name,
			i.indisunique,
			i.indisprimary,
			string_agg(a.attname, ',' ORDER BY k.ord) AS columns
		FROM pg_index i
		JOIN pg_class t ON t.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = t.relnamespace
		JOIN pg_class ic ON ic.oid = i.indexrelid
		JOIN LATERAL generate_subscripts(i.indkey, 1) AS k(ord) ON true
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = i.indkey[k.ord]
		WHERE n.nspname = current_schema()
		  AND t.relname = ?
		  AND k.ord < i.indnkeyatts
		GROUP BY ic.relname, i.indisunique, i.indisprimary
		ORDER BY ic.relname
	`
	idxRows, err := db.Raw(indexesSQL, tableName).Rows()
	if err != nil {
		return nil, err
	}
	indexes := make([]*entity.Index, 0)
	for idxRows.Next() {
		var (
			idxName    string
			isUnique   bool
			isPrimary  bool
			idxColumns string
		)
		if err := idxRows.Scan(&idxName, &isUnique, &isPrimary, &idxColumns); err != nil {
			idxRows.Close()
			return nil, err
		}
		idxType := entity.NormalKey
		if isPrimary {
			idxType = entity.PrimaryKey
			idxName = "PRIMARY"
		} else if isUnique {
			idxType = entity.UniqueKey
			idxName = pgLogicalIndexName(tableName, idxName)
		} else {
			idxName = pgLogicalIndexName(tableName, idxName)
		}
		index := &entity.Index{
			Name:    idxName,
			Type:    idxType,
			Columns: strings.Split(idxColumns, ","),
		}
		indexes = append(indexes, index)
	}
	if err := idxRows.Err(); err != nil {
		idxRows.Close()
		return nil, err
	}
	idxRows.Close()

	comment := tableComment
	return &entity.Table{
		Name:    name,
		Columns: columns,
		Indexes: indexes,
		Options: &entity.TableOption{
			Comment: &comment,
		},
	}, nil
}

func pgParseDataType(colType string) (entity.DataType, *int) {
	base := strings.TrimSpace(colType)
	var length *int
	if idx := strings.Index(base, "("); idx >= 0 {
		rest := base[idx+1:]
		if end := strings.Index(rest, ")"); end >= 0 {
			numPart := strings.TrimSpace(strings.Split(rest[:end], ",")[0])
			if n, err := strconv.Atoi(numPart); err == nil {
				length = &n
			}
		}
		base = strings.TrimSpace(base[:idx])
	}
	lower := strings.ToLower(base)
	switch lower {
	case "bigint", "int8":
		return entity.TypeBigInt, nil
	case "integer", "int4", "smallint", "int2", "int":
		return entity.TypeInt, nil
	case "character varying", "varchar", "character", "char", "bpchar":
		return entity.TypeVarchar, length
	case "text":
		return entity.TypeText, nil
	case "boolean", "bool":
		return entity.TypeBoolean, nil
	case "timestamp with time zone", "timestamp without time zone", "timestamp", "timestamptz":
		return entity.TypeTimestamp, nil
	case "json", "jsonb":
		return entity.TypeJson, nil
	case "real", "float4":
		return entity.TypeFloat, nil
	case "double precision", "float8":
		return entity.TypeDouble, nil
	default:
		return entity.DataType(strings.ToUpper(base)), length
	}
}

// normalizePGDefault converts a pg_get_expr() default expression into the raw
// value representation expected by entity.Column.DefaultValue.
func normalizePGDefault(expr string) string {
	s := strings.TrimSpace(expr)
	for {
		idx := pgLastTopLevelCast(s)
		if idx <= 0 {
			break
		}
		s = strings.TrimSpace(s[:idx])
	}
	if len(s) >= 2 && (s[0] == '\'' || strings.HasPrefix(strings.ToUpper(s), "E'")) {
		start := 0
		if s[0] == 'E' || s[0] == 'e' {
			start = 1
		}
		if start < len(s) && s[start] == '\'' && s[len(s)-1] == '\'' {
			inner := s[start+1 : len(s)-1]
			inner = strings.ReplaceAll(inner, "''", "'")
			return inner
		}
	}
	return s
}

func pgLastTopLevelCast(s string) int {
	inSingle, inDouble := false, false
	last := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inSingle {
			if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case ':':
			if i+1 < len(s) && s[i+1] == ':' {
				last = i
				i++
			}
		}
	}
	return last
}

func isValidIdentifier(name string) bool {
	match, _ := regexp.MatchString(`^[a-zA-Z_][a-zA-Z0-9_]*$`, name)
	return match
}

func escapeString(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func (p *postgresService) buildWhereClause(condition *rdb.ComplexCondition) (string, []interface{}, error) {
	if condition == nil {
		return "", nil, nil
	}
	if condition.Operator == "" {
		condition.Operator = entity.AND
	}
	if len(condition.NestedConditions) > 0 {
		return p.buildNestedConditions(condition)
	} else if len(condition.Conditions) > 0 {
		whereClauseString, values, err := p.buildWhereCondition(condition)
		return " WHERE " + whereClauseString, values, err
	}
	return "", nil, fmt.Errorf("empty condition: no nested or direct conditions found")
}

func (p *postgresService) buildWhereCondition(condition *rdb.ComplexCondition) (string, []interface{}, error) {
	var whereClause strings.Builder
	values := make([]interface{}, 0)
	for i, cond := range condition.Conditions {
		if i > 0 {
			whereClause.WriteString(fmt.Sprintf(" %s ", condition.Operator))
		}
		if !isValidIdentifier(cond.Field) {
			return "", nil, fmt.Errorf("invalid column name format: %s", cond.Field)
		}
		if cond.Operator == entity.OperatorIn || cond.Operator == entity.OperatorNotIn {
			if p.isSlice(cond.Value) {
				sliceValues, err := p.getSliceValues(cond.Value)
				if err != nil {
					return "", nil, fmt.Errorf("failed to process slice values: %v", err)
				}
				if len(sliceValues) == 0 {
					whereClause.WriteString(fmt.Sprintf("%s %s (NULL)", pgQuoteIdent(cond.Field), string(cond.Operator)))
				} else {
					placeholders := make([]string, len(sliceValues))
					for i := range placeholders {
						placeholders[i] = "?"
					}
					whereClause.WriteString(fmt.Sprintf("%s %s (%s)", pgQuoteIdent(cond.Field), string(cond.Operator), strings.Join(placeholders, ",")))
					values = append(values, sliceValues...)
				}
			} else {
				return "", nil, fmt.Errorf("IN operator requires a slice of values")
			}
		} else if cond.Operator == entity.OperatorIsNull || cond.Operator == entity.OperatorIsNotNull {
			whereClause.WriteString(fmt.Sprintf("%s %s", pgQuoteIdent(cond.Field), cond.Operator))
		} else {
			whereClause.WriteString(fmt.Sprintf("%s %s ?", pgQuoteIdent(cond.Field), cond.Operator))
			values = append(values, cond.Value)
		}
	}
	if whereClause.Len() > 0 {
		return whereClause.String(), values, nil
	}
	return "", values, nil
}

func (p *postgresService) buildNestedConditions(condition *rdb.ComplexCondition) (string, []interface{}, error) {
	var whereClause strings.Builder
	values := make([]interface{}, 0)
	whereClause.WriteString(" WHERE (")
	outerOp := condition.Operator
	if outerOp == "" {
		outerOp = entity.AND
	}
	for i, nested := range condition.NestedConditions {
		if i > 0 {
			whereClause.WriteString(fmt.Sprintf(" %s ", outerOp))
		}
		nestedClause, nestedValues, err := p.buildWhereCondition(nested)
		if err != nil {
			return "", nil, err
		}
		if len(nested.Conditions) > 1 {
			nestedClause = "(" + nestedClause + ")"
		}
		whereClause.WriteString(nestedClause)
		values = append(values, nestedValues...)
	}
	whereClause.WriteString(")")
	return whereClause.String(), values, nil
}
