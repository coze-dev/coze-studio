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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlparsercontract "github.com/coze-dev/coze-studio/backend/infra/sqlparser"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

func TestPostgresSQLParser_GetSQLOperation(t *testing.T) {
	p := NewPostgresSQLParser()
	cases := []struct {
		sql  string
		want sqlparsercontract.OperationType
	}{
		{"SELECT * FROM t", sqlparsercontract.OperationTypeSelect},
		{"INSERT INTO t (a) VALUES ($1)", sqlparsercontract.OperationTypeInsert},
		{"UPDATE t SET a = ? WHERE id = ?", sqlparsercontract.OperationTypeUpdate},
		{"DELETE FROM t WHERE id = 1", sqlparsercontract.OperationTypeDelete},
		{"CREATE TABLE t (id BIGINT)", sqlparsercontract.OperationTypeCreate},
		{"ALTER TABLE t ADD COLUMN a TEXT", sqlparsercontract.OperationTypeAlter},
		{"DROP TABLE IF EXISTS t", sqlparsercontract.OperationTypeDrop},
		{"TRUNCATE TABLE t", sqlparsercontract.OperationTypeTruncate},
	}
	for _, c := range cases {
		got, err := p.GetSQLOperation(c.sql)
		require.NoError(t, err, c.sql)
		assert.Equal(t, c.want, got, c.sql)
	}
}

func TestPostgresSQLParser_ParseAndModifySQL(t *testing.T) {
	p := NewPostgresSQLParser()
	mapping := map[string]sqlparsercontract.TableColumn{
		"users": {
			NewTableName: ptr.Of("table_123"),
			ColumnMap: map[string]string{
				"id":   "f_1",
				"name": "f_2",
				"age":  "f_3",
			},
		},
	}

	out, err := p.ParseAndModifySQL("SELECT id, name FROM users WHERE age > ? AND name ILIKE '%a%'", mapping)
	require.NoError(t, err)
	assert.Contains(t, out, `FROM table_123`)
	assert.Contains(t, out, "f_1")
	assert.Contains(t, out, "f_2")
	assert.Contains(t, out, "f_3")
	assert.Contains(t, out, "ILIKE")
	assert.Contains(t, out, "?")
	assert.NotContains(t, out, "$1")

	out, err = p.ParseAndModifySQL("SELECT u.id, u.name FROM users AS u WHERE u.age > 18", mapping)
	require.NoError(t, err)
	assert.Contains(t, out, "u.f_1")
	assert.Contains(t, out, "u.f_2")
	assert.Contains(t, out, "u.f_3")
	assert.Contains(t, out, "FROM table_123 AS u")

	out, err = p.ParseAndModifySQL("UPDATE users SET name = 'x' WHERE id = 1", mapping)
	require.NoError(t, err)
	assert.Contains(t, out, `UPDATE table_123`)
	assert.Contains(t, out, "SET f_2 = 'x'")
	assert.Contains(t, out, "WHERE f_1 = 1")

	out, err = p.ParseAndModifySQL("INSERT INTO users (id, name) VALUES (1, 'a'), (2, 'b')", mapping)
	require.NoError(t, err)
	assert.Contains(t, out, `INSERT INTO table_123(f_1, f_2) VALUES (1, 'a'), (2, 'b')`)

	out, err = p.ParseAndModifySQL("DELETE FROM users WHERE id IN (1, 2)", mapping)
	require.NoError(t, err)
	assert.Contains(t, out, `DELETE FROM table_123 WHERE f_1 IN (1, 2)`)

	// alias conflict
	_, err = p.ParseAndModifySQL("SELECT users.id FROM users AS users", mapping)
	assert.Error(t, err)

	// invalid mapping
	_, err = p.ParseAndModifySQL("SELECT id FROM users", map[string]sqlparsercontract.TableColumn{
		"users": {ColumnMap: map[string]string{"id": "", "": "x"}},
	})
	assert.Error(t, err)

	// textual PG expressions must stay executable
	out, err = p.ParseAndModifySQL("SELECT id, name::text, CURRENT_TIMESTAMP FROM users WHERE name ILIKE '%x%' ORDER BY id NULLS LAST LIMIT 10 OFFSET 5", mapping)
	require.NoError(t, err)
	assert.NotContains(t, out, "::STRING")
	assert.NotContains(t, out, "current_timestamp()")
	assert.Contains(t, out, "::TEXT")
	assert.Contains(t, out, "NULLS LAST")
}

func TestPostgresSQLParser_AddColumnsToInsertSQL(t *testing.T) {
	p := NewPostgresSQLParser()
	mapping := map[string]sqlparsercontract.TableColumn{
		"users": {
			NewTableName: ptr.Of("table_1"),
			ColumnMap:    map[string]string{"id": "f_1", "name": "f_2"},
		},
	}

	orig, err := p.ParseAndModifySQL("INSERT INTO users (name) VALUES ('a'), ('b')", mapping)
	require.NoError(t, err)

	// raw mode
	out, existing, err := p.AddColumnsToInsertSQL(orig,
		[]sqlparsercontract.ColumnValue{{ColName: "cid", Value: int64(9)}, {ColName: "uid", Value: "u1"}},
		&sqlparsercontract.PrimaryKeyValue{ColName: "id", Values: []interface{}{int64(101), int64(102)}},
		false)
	require.NoError(t, err)
	assert.False(t, existing["name"])
	assert.Contains(t, out, "cid")
	assert.Contains(t, out, "uid")
	assert.Contains(t, out, "101")
	assert.Contains(t, out, "102")

	// parameterized mode with ? placeholders
	orig2 := "INSERT INTO table_1 (f_2) VALUES (?), (?)"
	out2, existing2, err := p.AddColumnsToInsertSQL(orig2,
		[]sqlparsercontract.ColumnValue{{ColName: "cid"}, {ColName: "uid"}},
		&sqlparsercontract.PrimaryKeyValue{ColName: "id"}, true)
	require.NoError(t, err)
	assert.False(t, existing2["cid"])
	assert.Equal(t, 8, strings.Count(out2, "?"))
	assert.NotContains(t, out2, "$")

	// columns already present
	out3, existing3, err := p.AddColumnsToInsertSQL("INSERT INTO table_1 (f_2, cid) VALUES (1, 2)", []sqlparsercontract.ColumnValue{{ColName: "cid", Value: 9}}, nil, false)
	require.NoError(t, err)
	assert.Equal(t, "INSERT INTO table_1 (f_2, cid) VALUES (1, 2)", out3)
	assert.True(t, existing3["cid"])
}

func TestPostgresSQLParser_AppendFilterAndSelectFields(t *testing.T) {
	p := NewPostgresSQLParser()

	out, err := p.AppendSQLFilter("SELECT id FROM table_1 WHERE a = 1", sqlparsercontract.SQLFilterOpAnd, "uid = 'u1'")
	require.NoError(t, err)
	assert.Contains(t, out, "a = 1")
	assert.Contains(t, out, "uid = 'u1'")

	out, err = p.AppendSQLFilter("UPDATE table_1 SET a = 1", sqlparsercontract.SQLFilterOpAnd, "uid = 'u1'")
	require.NoError(t, err)
	assert.Contains(t, out, "WHERE")
	assert.Contains(t, out, "uid = 'u1'")

	out, err = p.AppendSQLFilter("DELETE FROM table_1", sqlparsercontract.SQLFilterOpAnd, "uid = 'u1'")
	require.NoError(t, err)
	assert.Contains(t, out, "WHERE uid = 'u1'")

	out, err = p.AddSelectFieldsToSelectSQL("SELECT name FROM users WHERE id = 1", []string{"_knowledge_slice_id"})
	require.NoError(t, err)
	assert.Contains(t, out, "_knowledge_slice_id")

	out, err = p.AddSelectFieldsToSelectSQL("SELECT * FROM users", []string{"_knowledge_slice_id"})
	require.NoError(t, err)
	assert.Equal(t, "SELECT * FROM users", out)

	out, err = p.AddSelectFieldsToSelectSQL("SELECT count(*) FROM users", []string{"_knowledge_slice_id"})
	require.NoError(t, err)
	assert.Equal(t, "SELECT count(*) FROM users", out)

	out, err = p.AddSelectFieldsToSelectSQL("SELECT name FROM users WHERE id = ?", []string{"_knowledge_slice_id"})
	require.NoError(t, err)
	assert.Contains(t, out, "_knowledge_slice_id")
	assert.Contains(t, out, "?")
}

func TestPostgresSQLParser_GetTableNameAndInsertNums(t *testing.T) {
	p := NewPostgresSQLParser()
	cases := []string{
		"SELECT id FROM my_table",
		"SELECT a.id FROM my_table AS a JOIN other ON a.id = other.id",
		"INSERT INTO my_table (a) VALUES (1)",
		"UPDATE my_table SET a = 1",
		"DELETE FROM my_table WHERE id = 1",
	}
	for _, c := range cases {
		got, err := p.GetTableName(c)
		require.NoError(t, err, c)
		assert.Equal(t, "my_table", got, c)
	}

	n, err := p.GetInsertDataNums("INSERT INTO t (a) VALUES (1), (2), (3)")
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	n, err = p.GetInsertDataNums("INSERT INTO t (a) VALUES ($1), ($2)")
	require.NoError(t, err)
	assert.Equal(t, 2, n)
}
