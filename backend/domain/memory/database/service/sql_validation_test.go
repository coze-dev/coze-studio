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
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/coze-dev/coze-studio/backend/infra/sqlparser"
	sqlparserImpl "github.com/coze-dev/coze-studio/backend/infra/sqlparser/impl/sqlparser"
	"github.com/coze-dev/coze-studio/backend/pkg/lang/ptr"
)

func setupSQLParser(t *testing.T) {
	prev := sqlparser.New
	sqlparser.New = sqlparserImpl.NewSQLParser
	t.Cleanup(func() {
		sqlparser.New = prev
	})
}

func TestValidateParsedSQL(t *testing.T) {
	setupSQLParser(t)

	const boundTable = "table_123"
	tests := []struct {
		name    string
		sql     string
		wantErr bool
	}{
		{
			name: "bound table",
			sql:  "SELECT * FROM table_123 WHERE id = 1",
		},
		{
			name: "bound table with alias",
			sql:  "SELECT * FROM table_123 AS t WHERE t.id = 1",
		},
		{
			name: "bound table in subquery",
			sql:  "SELECT * FROM table_123 WHERE id IN (SELECT id FROM table_123)",
		},
		{
			name: "select without table",
			sql:  "SELECT 1",
		},
		{
			name: "dual",
			sql:  "SELECT 1 FROM dual",
		},
		{
			name:    "other physical table",
			sql:     "SELECT * FROM table_456",
			wantErr: true,
		},
		{
			name:    "other physical table in parenthesized from",
			sql:     "SELECT * FROM (table_456)",
			wantErr: true,
		},
		{
			name:    "other physical table in subquery",
			sql:     "SELECT * FROM table_123 WHERE id IN (SELECT id FROM table_456)",
			wantErr: true,
		},
		{
			name:    "other physical table in delete",
			sql:     "DELETE FROM table_456 WHERE id = 1",
			wantErr: true,
		},
		{
			name:    "other physical table in drop",
			sql:     "DROP TABLE table_456",
			wantErr: true,
		},
		{
			name:    "schema qualified bound table",
			sql:     "SELECT * FROM other_db.table_123",
			wantErr: true,
		},
		{
			name:    "schema qualified other table",
			sql:     "SELECT * FROM other_db.table_456",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateParsedSQL(tt.sql, boundTable)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestCustomSQLRejectsUnboundTables(t *testing.T) {
	setupSQLParser(t)

	const (
		logicalTable  = "my_logical_table"
		physicalTable = "table_123"
	)
	mapping := map[string]sqlparser.TableColumn{
		logicalTable: {
			NewTableName: ptr.Of(physicalTable),
		},
	}

	tests := []struct {
		name    string
		sql     string
		wantErr bool
	}{
		{
			name: "bound logical table select",
			sql:  "SELECT * FROM my_logical_table WHERE id = 1",
		},
		{
			name: "bound logical table update",
			sql:  "UPDATE my_logical_table SET name = 'x' WHERE id = 1",
		},
		{
			name: "bound logical table insert",
			sql:  "INSERT INTO my_logical_table (name) VALUES ('x')",
		},
		{
			name: "bound physical table",
			sql:  "SELECT * FROM table_123",
		},
		{
			name: "bound logical table self comma join",
			sql:  "SELECT * FROM my_logical_table a, my_logical_table b WHERE a.id = b.id",
		},
		{
			name: "bound logical table multi-table delete",
			sql:  "DELETE a FROM my_logical_table a, my_logical_table b WHERE a.id = b.id",
		},
		{
			name:    "other physical table",
			sql:     "SELECT * FROM table_456",
			wantErr: true,
		},
		{
			name:    "other physical table in comma join",
			sql:     "SELECT * FROM my_logical_table, table_456 WHERE 1 = 1",
			wantErr: true,
		},
		{
			name:    "other physical table in subquery",
			sql:     "SELECT * FROM my_logical_table WHERE id IN (SELECT id FROM table_456)",
			wantErr: true,
		},
		{
			name:    "other physical table delete",
			sql:     "DELETE FROM table_456 WHERE id = 1",
			wantErr: true,
		},
		{
			name:    "other physical table drop",
			sql:     "DROP TABLE table_456",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateCustomSQL(tt.sql); err != nil {
				if !tt.wantErr {
					t.Fatalf("validateCustomSQL returned unexpected error: %v", err)
				}
				return
			}

			parsedSQL, err := sqlparser.New().ParseAndModifySQL(tt.sql, mapping)
			if err != nil {
				t.Fatalf("ParseAndModifySQL failed: %v", err)
			}

			err = validateParsedSQL(parsedSQL, physicalTable)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}
