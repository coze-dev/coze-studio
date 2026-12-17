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

package sqlparser

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/cockroachdb/cockroachdb-parser/pkg/sql/parser"
	"github.com/cockroachdb/cockroachdb-parser/pkg/sql/sem/tree"

	sqlparsercontract "github.com/coze-dev/coze-studio/backend/infra/sqlparser"
)

const pgTreePkgPath = "github.com/cockroachdb/cockroachdb-parser/pkg/sql/sem/tree"

// postgresImpl implements the SQLParser interface on top of a PostgreSQL
// compatible (pure Go) parser. All SQL emitted by this implementation is
// valid PostgreSQL syntax and uses "?" placeholders so that it can be executed
// through GORM's raw SQL binding.
type postgresImpl struct{}

// NewPostgresSQLParser creates a SQL parser for PostgreSQL dialect.
func NewPostgresSQLParser() sqlparsercontract.SQLParser {
	return &postgresImpl{}
}

// ParseAndModifySQL parses SQL and replaces table/column names according to the provided message.
func (p *postgresImpl) ParseAndModifySQL(sql string, tableColumns map[string]sqlparsercontract.TableColumn) (string, error) {
	if len(tableColumns) == 0 {
		return sql, nil
	}

	for originalTableName, tableColumn := range tableColumns {
		if originalTableName == "" {
			return "", fmt.Errorf("original TableName must be non-empty")
		}
		if tableColumn.ColumnMap != nil {
			for key, value := range tableColumn.ColumnMap {
				if (key == "") != (value == "") {
					return "", fmt.Errorf("ColumnMap key and value must be either both empty or both non-empty")
				}
			}
		}
	}

	stmt, err := pgParseOne(sql)
	if err != nil {
		return "", err
	}

	mappings := newPGTableMappings(tableColumns)
	aliases := collectPGAliases(stmt.AST)
	for alias := range aliases {
		if _, ok := mappings.lookupTable(alias); ok {
			return "", fmt.Errorf("alisa table name should not equal with origin table name")
		}
	}

	mappings.rewriteStatement(stmt.AST, aliases)
	return pgFormatAndRestore(stmt.AST, stmt.HadQuestion), nil
}

// GetSQLOperation identifies the operation type in the SQL statement.
func (p *postgresImpl) GetSQLOperation(sql string) (sqlparsercontract.OperationType, error) {
	if strings.TrimSpace(sql) == "" {
		return sqlparsercontract.OperationTypeUnknown, fmt.Errorf("empty SQL statement")
	}
	stmt, err := pgParseOne(sql)
	if err != nil {
		return sqlparsercontract.OperationTypeUnknown, err
	}

	switch stmt.AST.(type) {
	case *tree.Select:
		return sqlparsercontract.OperationTypeSelect, nil
	case *tree.Insert:
		return sqlparsercontract.OperationTypeInsert, nil
	case *tree.Update:
		return sqlparsercontract.OperationTypeUpdate, nil
	case *tree.Delete:
		return sqlparsercontract.OperationTypeDelete, nil
	case *tree.CreateTable:
		return sqlparsercontract.OperationTypeCreate, nil
	case *tree.AlterTable:
		return sqlparsercontract.OperationTypeAlter, nil
	case *tree.DropTable:
		return sqlparsercontract.OperationTypeDrop, nil
	case *tree.Truncate:
		return sqlparsercontract.OperationTypeTruncate, nil
	default:
		return sqlparsercontract.OperationTypeUnknown, nil
	}
}

// AddColumnsToInsertSQL adds columns to the INSERT SQL statement.
func (p *postgresImpl) AddColumnsToInsertSQL(origSQL string, addCols []sqlparsercontract.ColumnValue, primaryKeyValue *sqlparsercontract.PrimaryKeyValue, isParam bool) (string, map[string]bool, error) {
	if len(addCols) == 0 {
		return origSQL, nil, nil
	}

	stmt, err := pgParseOne(origSQL)
	if err != nil {
		return "", nil, err
	}
	insertStmt, ok := stmt.AST.(*tree.Insert)
	if !ok {
		return "", nil, fmt.Errorf("not an INSERT statement")
	}

	existingCols := make(map[string]bool)
	for _, col := range insertStmt.Columns {
		existingCols[string(col)] = true
	}

	colsToAdd := make([]sqlparsercontract.ColumnValue, 0, len(addCols))
	for _, colVal := range addCols {
		if !existingCols[colVal.ColName] {
			colsToAdd = append(colsToAdd, colVal)
		}
	}
	if len(colsToAdd) == 0 && (primaryKeyValue == nil || existingCols[primaryKeyValue.ColName]) {
		return origSQL, existingCols, nil
	}

	rows, ok := extractPGInsertRows(insertStmt)
	if !ok {
		return "", nil, fmt.Errorf("not an INSERT VALUES statement")
	}
	rowCount := len(rows)

	for _, colVal := range colsToAdd {
		insertStmt.Columns = append(insertStmt.Columns, tree.Name(colVal.ColName))
	}
	addPrimaryKey := primaryKeyValue != nil && !existingCols[primaryKeyValue.ColName]
	if addPrimaryKey {
		insertStmt.Columns = append(insertStmt.Columns, tree.Name(primaryKeyValue.ColName))
	}

	nextPlaceholder := stmt.NumPlaceholders
	for i := 0; i < rowCount; i++ {
		for _, colVal := range colsToAdd {
			if isParam {
				rows[i] = append(rows[i], &tree.Placeholder{Idx: tree.PlaceholderIdx(nextPlaceholder)})
				nextPlaceholder++
			} else {
				expr, err := pgToDatumExpr(colVal.Value)
				if err != nil {
					return "", nil, err
				}
				rows[i] = append(rows[i], expr)
			}
		}
		if addPrimaryKey {
			if isParam {
				rows[i] = append(rows[i], &tree.Placeholder{Idx: tree.PlaceholderIdx(nextPlaceholder)})
				nextPlaceholder++
			} else {
				var val interface{}
				if i < len(primaryKeyValue.Values) {
					val = primaryKeyValue.Values[i]
				}
				expr, err := pgToDatumExpr(val)
				if err != nil {
					return "", nil, err
				}
				rows[i] = append(rows[i], expr)
			}
		}
	}

	return pgFormatAndRestore(stmt.AST, stmt.HadQuestion), existingCols, nil
}

// GetTableName extracts the table name from a SQL statement.
func (p *postgresImpl) GetTableName(sql string) (string, error) {
	if strings.TrimSpace(sql) == "" {
		return "", fmt.Errorf("empty SQL statement")
	}
	stmt, err := pgParseOne(sql)
	if err != nil {
		return "", err
	}

	switch s := stmt.AST.(type) {
	case *tree.Select:
		name, err := firstPGTableNameFromSelect(s)
		if err != nil {
			return "", err
		}
		return name, nil
	case *tree.Insert:
		name := extractPGTableName(s.Table)
		if name == "" {
			return "", fmt.Errorf("no table found in INSERT")
		}
		return name, nil
	case *tree.Update:
		name := extractPGTableName(s.Table)
		if name == "" {
			return "", fmt.Errorf("no table found in UPDATE")
		}
		return name, nil
	case *tree.Delete:
		name := extractPGTableName(s.Table)
		if name == "" {
			return "", fmt.Errorf("no table found in DELETE")
		}
		return name, nil
	default:
		return "", fmt.Errorf("unsupported SQL statement type for table name extraction")
	}
}

func firstPGTableNameFromSelect(s *tree.Select) (string, error) {
	if s == nil {
		return "", fmt.Errorf("no table found in SELECT")
	}
	switch sel := s.Select.(type) {
	case *tree.SelectClause:
		if len(sel.From.Tables) == 0 {
			return "", fmt.Errorf("no table found in SELECT")
		}
		name := extractPGTableName(sel.From.Tables[0])
		if name == "" {
			return "", fmt.Errorf("unsupported SELECT FROM structure")
		}
		return name, nil
	case *tree.ParenSelect:
		return firstPGTableNameFromSelect(sel.Select)
	case *tree.UnionClause:
		return firstPGTableNameFromSelect(sel.Left)
	default:
		return "", fmt.Errorf("no table found in SELECT")
	}
}

// GetInsertDataNums extracts the number of rows to be inserted from a SQL statement.
func (p *postgresImpl) GetInsertDataNums(sql string) (int, error) {
	stmt, err := pgParseOne(sql)
	if err != nil {
		return 0, err
	}
	insert, ok := stmt.AST.(*tree.Insert)
	if !ok {
		return 0, fmt.Errorf("not an insert statement")
	}
	rows, ok := extractPGInsertRows(insert)
	if !ok {
		return 0, nil
	}
	return len(rows), nil
}

// AppendSQLFilter appends a filter condition to the SQL statement.
func (p *postgresImpl) AppendSQLFilter(sql string, op sqlparsercontract.SQLFilterOp, filter string) (string, error) {
	if strings.TrimSpace(sql) == "" {
		return "", fmt.Errorf("empty SQL statement")
	}
	if op == "" || (op != sqlparsercontract.SQLFilterOpAnd && op != sqlparsercontract.SQLFilterOpOr) {
		return "", fmt.Errorf("invalid filter operator: %s", op)
	}
	if strings.TrimSpace(filter) == "" {
		return "", fmt.Errorf("empty filter condition")
	}

	stmt, err := pgParseOne(sql)
	if err != nil {
		return "", err
	}

	filterStmt, err := pgParseOne(fmt.Sprintf("SELECT * FROM tmp WHERE %s", filter))
	if err != nil {
		return "", fmt.Errorf("parse filter condition failed: %v", err)
	}
	filterSelect, ok := filterStmt.AST.(*tree.Select)
	if !ok {
		return "", fmt.Errorf("parse filter condition failed: not a select statement")
	}
	filterClause, ok := filterSelect.Select.(*tree.SelectClause)
	if !ok || filterClause.Where == nil {
		return "", fmt.Errorf("parse filter condition failed")
	}
	newExpr := filterClause.Where.Expr

	switch s := stmt.AST.(type) {
	case *tree.Select:
		sel, ok := s.Select.(*tree.SelectClause)
		if !ok {
			return "", fmt.Errorf("append filter condition failed: only support simple SELECT/UPDATE/DELETE")
		}
		if sel.Where == nil {
			sel.Where = tree.NewWhere(tree.AstWhere, newExpr)
		} else {
			sel.Where.Expr = mergePGWhereExpr(sel.Where.Expr, newExpr, op)
		}
	case *tree.Update:
		if s.Where == nil {
			s.Where = tree.NewWhere(tree.AstWhere, newExpr)
		} else {
			s.Where.Expr = mergePGWhereExpr(s.Where.Expr, newExpr, op)
		}
	case *tree.Delete:
		if s.Where == nil {
			s.Where = tree.NewWhere(tree.AstWhere, newExpr)
		} else {
			s.Where.Expr = mergePGWhereExpr(s.Where.Expr, newExpr, op)
		}
	default:
		return "", fmt.Errorf("append filter condition failed: only support SELECT/UPDATE/DELETE")
	}

	return pgFormatAndRestore(stmt.AST, stmt.HadQuestion), nil
}

func mergePGWhereExpr(left, right tree.Expr, op sqlparsercontract.SQLFilterOp) tree.Expr {
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	switch op {
	case sqlparsercontract.SQLFilterOpAnd:
		return &tree.AndExpr{Left: left, Right: right}
	case sqlparsercontract.SQLFilterOpOr:
		return &tree.OrExpr{Left: left, Right: right}
	default:
		return left
	}
}

// AddSelectFieldsToSelectSQL adds select fields to a SELECT statement.
func (p *postgresImpl) AddSelectFieldsToSelectSQL(origSQL string, cols []string) (string, error) {
	if strings.TrimSpace(origSQL) == "" {
		return "", fmt.Errorf("empty SQL statement")
	}
	stmt, err := pgParseOne(origSQL)
	if err != nil {
		return "", err
	}
	sel, ok := stmt.AST.(*tree.Select)
	if !ok {
		return "", fmt.Errorf("not a select statement")
	}
	clause, ok := sel.Select.(*tree.SelectClause)
	if !ok {
		return "", fmt.Errorf("not a select statement")
	}
	if pgContainsAggregate(clause) || pgIsSelectAll(clause) {
		return origSQL, nil
	}
	for _, col := range cols {
		if col == "" {
			continue
		}
		var parts tree.NameParts
		parts[0] = col
		clause.Exprs = append(clause.Exprs, tree.SelectExpr{
			Expr: &tree.UnresolvedName{NumParts: 1, Parts: parts},
		})
	}
	return pgFormatAndRestore(stmt.AST, stmt.HadQuestion), nil
}

// ---------------------------------------------------------------------------
// Parsing / formatting helpers
// ---------------------------------------------------------------------------

type pgParsedStatement struct {
	AST             tree.Statement
	NumPlaceholders int
	HadQuestion     bool
}

func pgParseOne(sql string) (*pgParsedStatement, error) {
	processed, hadQuestion := preprocessQuestionPlaceholders(sql)
	parsed, err := parser.ParseOne(processed)
	if err != nil {
		return nil, fmt.Errorf("failed to parse SQL: %v", err)
	}
	if parsed.AST == nil {
		return nil, fmt.Errorf("failed to parse SQL: empty statement")
	}
	return &pgParsedStatement{
		AST:             parsed.AST,
		NumPlaceholders: parsed.NumPlaceholders,
		HadQuestion:     hadQuestion,
	}, nil
}

func pgFormatAndRestore(stmt tree.Statement, hadQuestion bool) string {
	out := tree.AsStringWithFlags(stmt, tree.FmtSimple)
	out = sanitizePGFormattedSQL(out)
	if hadQuestion {
		out = restoreQuestionPlaceholders(out)
	}
	return out
}

// preprocessQuestionPlaceholders rewrites "?" placeholders (outside string
// literals, quoted identifiers, comments and dollar-quoted strings) to "$N".
func preprocessQuestionPlaceholders(sql string) (string, bool) {
	var b strings.Builder
	b.Grow(len(sql) + 8)
	hadQuestion := false
	count := 0
	i, n := 0, len(sql)
	for i < n {
		c := sql[i]
		switch {
		case c == '\'':
			start := i
			i++
			for i < n {
				if sql[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sql[i] == '\'' {
					if i+1 < n && sql[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sql[start:i])
		case c == '"':
			start := i
			i++
			for i < n {
				if sql[i] == '"' {
					if i+1 < n && sql[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sql[start:i])
		case c == '-' && i+1 < n && sql[i+1] == '-':
			start := i
			i += 2
			for i < n && sql[i] != '\n' {
				i++
			}
			b.WriteString(sql[start:i])
		case c == '/' && i+1 < n && sql[i+1] == '*':
			start := i
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if sql[i] == '/' && i+1 < n && sql[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if sql[i] == '*' && i+1 < n && sql[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			b.WriteString(sql[start:i])
		case c == '$':
			if tag, ok := matchDollarQuoteTag(sql, i); ok {
				start := i
				i += len(tag)
				if idx := strings.Index(sql[i:], tag); idx >= 0 {
					i += idx + len(tag)
				} else {
					i = n
				}
				b.WriteString(sql[start:i])
			} else {
				b.WriteByte(c)
				i++
			}
		case c == '?':
			hadQuestion = true
			count++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(count))
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), hadQuestion
}

// matchDollarQuoteTag reports whether sql[i:] starts a PostgreSQL dollar-quoted
// string (e.g. $$...$$ or $tag$...$tag$) and returns the opening tag.
func matchDollarQuoteTag(sql string, i int) (string, bool) {
	if i >= len(sql) || sql[i] != '$' {
		return "", false
	}
	j := i + 1
	for j < len(sql) {
		c := sql[j]
		if c == '$' {
			return sql[i : j+1], true
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || (j > i+1 && c >= '0' && c <= '9') {
			j++
			continue
		}
		return "", false
	}
	return "", false
}

var (
	rePGDollarPlaceholder = regexp.MustCompile(`\$[0-9]+`)
	rePGNoParenFunc       = regexp.MustCompile(`(?i)\b(current_timestamp|current_date|current_time|localtimestamp|localtime|current_user|session_user|current_role|current_catalog|user)\s*\(\s*\)`)
	rePGCastString        = regexp.MustCompile(`(?i)(::\s*)string\b`)
	rePGCastBytes         = regexp.MustCompile(`(?i)(::\s*)bytes\b`)
	rePGAsString          = regexp.MustCompile(`(?i)(\bAS\s+)string\b`)
	rePGAsBytes           = regexp.MustCompile(`(?i)(\bAS\s+)bytes\b`)
)

func sanitizePGFormattedSQL(sql string) string {
	return transformPGCodeSegments(sql, func(code string) string {
		code = rePGNoParenFunc.ReplaceAllString(code, "$1")
		code = rePGCastString.ReplaceAllString(code, "${1}TEXT")
		code = rePGCastBytes.ReplaceAllString(code, "${1}BYTEA")
		code = rePGAsString.ReplaceAllString(code, "${1}TEXT")
		code = rePGAsBytes.ReplaceAllString(code, "${1}BYTEA")
		return code
	})
}

func restoreQuestionPlaceholders(sql string) string {
	return transformPGCodeSegments(sql, func(code string) string {
		return rePGDollarPlaceholder.ReplaceAllString(code, "?")
	})
}

// transformPGCodeSegments applies fn to the parts of sql outside of string
// literals, quoted identifiers, comments and dollar-quoted strings.
func transformPGCodeSegments(sql string, fn func(code string) string) string {
	var out strings.Builder
	var code strings.Builder
	flushCode := func() {
		if code.Len() > 0 {
			out.WriteString(fn(code.String()))
			code.Reset()
		}
	}
	i, n := 0, len(sql)
	for i < n {
		c := sql[i]
		switch {
		case c == '\'':
			flushCode()
			start := i
			i++
			for i < n {
				if sql[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sql[i] == '\'' {
					if i+1 < n && sql[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			out.WriteString(sql[start:i])
		case c == '"':
			flushCode()
			start := i
			i++
			for i < n {
				if sql[i] == '"' {
					if i+1 < n && sql[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			out.WriteString(sql[start:i])
		case c == '-' && i+1 < n && sql[i+1] == '-':
			flushCode()
			start := i
			i += 2
			for i < n && sql[i] != '\n' {
				i++
			}
			out.WriteString(sql[start:i])
		case c == '/' && i+1 < n && sql[i+1] == '*':
			flushCode()
			start := i
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if sql[i] == '/' && i+1 < n && sql[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if sql[i] == '*' && i+1 < n && sql[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			out.WriteString(sql[start:i])
		case c == '$':
			if tag, ok := matchDollarQuoteTag(sql, i); ok {
				flushCode()
				start := i
				i += len(tag)
				if idx := strings.Index(sql[i:], tag); idx >= 0 {
					i += idx + len(tag)
				} else {
					i = n
				}
				out.WriteString(sql[start:i])
			} else {
				code.WriteByte(c)
				i++
			}
		default:
			code.WriteByte(c)
			i++
		}
	}
	flushCode()
	return out.String()
}

// ---------------------------------------------------------------------------
// AST traversal helpers
// ---------------------------------------------------------------------------

func walkPGTree(v reflect.Value, visit func(reflect.Value), seen map[uintptr]bool) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if v.Type().Elem().PkgPath() != pgTreePkgPath {
			return
		}
		ptr := v.Pointer()
		if seen[ptr] {
			return
		}
		seen[ptr] = true
		visit(v)
		walkPGTree(v.Elem(), visit, seen)
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		walkPGTree(v.Elem(), visit, seen)
	case reflect.Struct:
		if v.Type().PkgPath() != pgTreePkgPath {
			return
		}
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if !field.CanInterface() {
				continue
			}
			walkPGTree(field, visit, seen)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walkPGTree(v.Index(i), visit, seen)
		}
	}
}

func extractPGTableName(te tree.TableExpr) string {
	switch t := te.(type) {
	case *tree.TableName:
		return string(t.ObjectName)
	case *tree.AliasedTableExpr:
		return extractPGTableName(t.Expr)
	case *tree.ParenTableExpr:
		return extractPGTableName(t.Expr)
	case *tree.JoinTableExpr:
		if name := extractPGTableName(t.Left); name != "" {
			return name
		}
		return extractPGTableName(t.Right)
	default:
		return ""
	}
}

func extractPGInsertRows(insert *tree.Insert) ([]tree.Exprs, bool) {
	if insert == nil || insert.Rows == nil {
		return nil, false
	}
	switch sel := insert.Rows.Select.(type) {
	case *tree.ValuesClause:
		return sel.Rows, true
	case *tree.LiteralValuesClause:
		if sel.Rows == nil {
			return nil, true
		}
		rows := make([]tree.Exprs, 0, sel.Rows.NumRows())
		for i := 0; i < sel.Rows.NumRows(); i++ {
			exprs := make(tree.Exprs, 0, sel.Rows.NumCols())
			for j := 0; j < sel.Rows.NumCols(); j++ {
				exprs = append(exprs, sel.Rows.Get(i, j))
			}
			rows = append(rows, exprs)
		}
		return rows, true
	default:
		return nil, false
	}
}

func collectPGAliases(stmt tree.Statement) map[string]string {
	aliases := make(map[string]string)
	walkPGTree(reflect.ValueOf(stmt), func(v reflect.Value) {
		ate, ok := v.Interface().(*tree.AliasedTableExpr)
		if !ok || ate.As.Alias == "" {
			return
		}
		if name := extractPGTableName(ate.Expr); name != "" {
			aliases[strings.ToLower(string(ate.As.Alias))] = strings.ToLower(name)
		}
	}, make(map[uintptr]bool))
	return aliases
}

// ---------------------------------------------------------------------------
// Table / column remapping
// ---------------------------------------------------------------------------

type pgColumnMap struct {
	exact map[string]string
	fold  map[string]string
}

func newPGColumnMap(m map[string]string) *pgColumnMap {
	cm := &pgColumnMap{
		exact: make(map[string]string, len(m)),
		fold:  make(map[string]string, len(m)),
	}
	for k, v := range m {
		cm.exact[k] = v
		cm.fold[strings.ToLower(k)] = v
	}
	return cm
}

func (c *pgColumnMap) lookup(name string) (string, bool) {
	if c == nil {
		return "", false
	}
	if v, ok := c.exact[name]; ok {
		return v, true
	}
	v, ok := c.fold[strings.ToLower(name)]
	return v, ok
}

type pgTableMapping struct {
	original string
	newTable string
	columns  *pgColumnMap
}

type pgTableMappings struct {
	exact map[string]*pgTableMapping
	fold  map[string]*pgTableMapping
	order []string
}

func newPGTableMappings(tableColumns map[string]sqlparsercontract.TableColumn) *pgTableMappings {
	m := &pgTableMappings{
		exact: make(map[string]*pgTableMapping, len(tableColumns)),
		fold:  make(map[string]*pgTableMapping, len(tableColumns)),
	}
	keys := make([]string, 0, len(tableColumns))
	for k := range tableColumns {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		tc := tableColumns[k]
		tm := &pgTableMapping{
			original: k,
			columns:  newPGColumnMap(tc.ColumnMap),
		}
		if tc.NewTableName != nil {
			tm.newTable = *tc.NewTableName
		}
		m.exact[k] = tm
		m.fold[strings.ToLower(k)] = tm
		m.order = append(m.order, k)
	}
	return m
}

func (m *pgTableMappings) lookupTable(name string) (*pgTableMapping, bool) {
	if m == nil {
		return nil, false
	}
	if tm, ok := m.exact[name]; ok {
		return tm, true
	}
	tm, ok := m.fold[strings.ToLower(name)]
	return tm, ok
}

func (m *pgTableMappings) lookupAnyColumn(name string) (string, bool) {
	for _, k := range m.order {
		if nc, ok := m.exact[k].columns.lookup(name); ok {
			return nc, true
		}
	}
	return "", false
}

func (m *pgTableMappings) rewriteStatement(stmt tree.Statement, aliases map[string]string) {
	walkPGTree(reflect.ValueOf(stmt), func(v reflect.Value) {
		switch n := v.Interface().(type) {
		case *tree.TableName:
			if tm, ok := m.lookupTable(string(n.ObjectName)); ok && tm.newTable != "" {
				n.ObjectName = tree.Name(tm.newTable)
			}
		case *tree.UnresolvedName:
			m.rewriteUnresolvedName(n, aliases)
		case *tree.Insert:
			m.rewriteInsertColumns(n)
		case *tree.Update:
			m.rewriteUpdateColumns(n)
		}
	}, make(map[uintptr]bool))
}

func (m *pgTableMappings) rewriteQualifier(qual string, aliases map[string]string, set func(newName string)) {
	if orig, ok := aliases[strings.ToLower(qual)]; ok {
		// Alias stays as-is; column mapping is resolved via original table name.
		_ = orig
		return
	}
	if tm, ok := m.lookupTable(qual); ok && tm.newTable != "" {
		set(tm.newTable)
	}
}

func (m *pgTableMappings) rewriteUnresolvedName(n *tree.UnresolvedName, aliases map[string]string) {
	if n == nil || n.NumParts <= 0 {
		return
	}
	if n.Star {
		if n.NumParts >= 2 {
			qual := n.Parts[1]
			m.rewriteQualifier(qual, aliases, func(newName string) { n.Parts[1] = newName })
		}
		return
	}
	if n.NumParts >= 2 {
		qual := n.Parts[1]
		if orig, ok := aliases[strings.ToLower(qual)]; ok {
			if tm, ok2 := m.lookupTable(orig); ok2 {
				if nc, ok3 := tm.columns.lookup(n.Parts[0]); ok3 {
					n.Parts[0] = nc
				}
			}
			return
		}
		if tm, ok := m.lookupTable(qual); ok {
			if tm.newTable != "" {
				n.Parts[1] = tm.newTable
			}
			if nc, ok2 := tm.columns.lookup(n.Parts[0]); ok2 {
				n.Parts[0] = nc
			}
		}
		return
	}
	if nc, ok := m.lookupAnyColumn(n.Parts[0]); ok {
		n.Parts[0] = nc
	}
}

func (m *pgTableMappings) rewriteInsertColumns(n *tree.Insert) {
	var target *pgTableMapping
	if name := extractPGTableName(n.Table); name != "" {
		target, _ = m.lookupTable(name)
	}
	for i, col := range n.Columns {
		if target != nil {
			if nc, ok := target.columns.lookup(string(col)); ok {
				n.Columns[i] = tree.Name(nc)
				continue
			}
			continue
		}
		if nc, ok := m.lookupAnyColumn(string(col)); ok {
			n.Columns[i] = tree.Name(nc)
		}
	}
}

func (m *pgTableMappings) rewriteUpdateColumns(n *tree.Update) {
	var target *pgTableMapping
	if name := extractPGTableName(n.Table); name != "" {
		target, _ = m.lookupTable(name)
	}
	for _, expr := range n.Exprs {
		for i, col := range expr.Names {
			if target != nil {
				if nc, ok := target.columns.lookup(string(col)); ok {
					expr.Names[i] = tree.Name(nc)
				}
				continue
			}
			if nc, ok := m.lookupAnyColumn(string(col)); ok {
				expr.Names[i] = tree.Name(nc)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Misc helpers
// ---------------------------------------------------------------------------

func pgToDatumExpr(value interface{}) (tree.Expr, error) {
	switch v := value.(type) {
	case nil:
		return tree.DNull, nil
	case string:
		return tree.NewDString(v), nil
	case []byte:
		return tree.NewDString(string(v)), nil
	case bool:
		return tree.MakeDBool(tree.DBool(v)), nil
	case int:
		return tree.NewDInt(tree.DInt(v)), nil
	case int8:
		return tree.NewDInt(tree.DInt(v)), nil
	case int16:
		return tree.NewDInt(tree.DInt(v)), nil
	case int32:
		return tree.NewDInt(tree.DInt(v)), nil
	case int64:
		return tree.NewDInt(tree.DInt(v)), nil
	case uint:
		return tree.NewDInt(tree.DInt(v)), nil
	case uint8:
		return tree.NewDInt(tree.DInt(v)), nil
	case uint16:
		return tree.NewDInt(tree.DInt(v)), nil
	case uint32:
		return tree.NewDInt(tree.DInt(v)), nil
	case uint64:
		return tree.NewDInt(tree.DInt(v)), nil
	case float32:
		return tree.NewDFloat(tree.DFloat(v)), nil
	case float64:
		return tree.NewDFloat(tree.DFloat(v)), nil
	default:
		return tree.NewDString(fmt.Sprint(v)), nil
	}
}

var pgAggregateFunctions = map[string]bool{
	"count": true, "sum": true, "avg": true, "min": true, "max": true,
	"string_agg": true, "array_agg": true, "json_agg": true, "jsonb_agg": true,
	"json_object_agg": true, "jsonb_object_agg": true, "json_agg_strict": true,
	"jsonb_agg_strict": true, "bool_and": true, "bool_or": true, "every": true,
	"bit_and": true, "bit_or": true, "bit_xor": true, "stddev": true,
	"stddev_pop": true, "stddev_samp": true, "variance": true, "var_pop": true,
	"var_samp": true, "percentile_cont": true, "percentile_disc": true,
	"mode": true, "grouping": true, "xmlagg": true, "range_agg": true,
	"range_intersect_agg": true, "corr": true, "covar_pop": true, "covar_samp": true,
}

func pgContainsAggregate(clause *tree.SelectClause) bool {
	found := false
	visit := func(v reflect.Value) {
		if found {
			return
		}
		fe, ok := v.Interface().(*tree.FuncExpr)
		if !ok {
			return
		}
		name := strings.ToLower(strings.TrimSpace(fe.Func.String()))
		if idx := strings.LastIndex(name, "."); idx >= 0 {
			name = name[idx+1:]
		}
		if pgAggregateFunctions[name] || strings.HasPrefix(name, "regr_") {
			found = true
		}
	}
	seen := make(map[uintptr]bool)
	walkPGTree(reflect.ValueOf(clause.Exprs), visit, seen)
	if clause.Having != nil {
		walkPGTree(reflect.ValueOf(clause.Having), visit, seen)
	}
	return found
}

func pgIsSelectAll(clause *tree.SelectClause) bool {
	for _, field := range clause.Exprs {
		switch e := field.Expr.(type) {
		case tree.UnqualifiedStar:
			return true
		case *tree.UnresolvedName:
			if e.Star {
				return true
			}
		case *tree.AllColumnsSelector:
			return true
		}
	}
	return false
}
