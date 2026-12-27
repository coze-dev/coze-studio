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

package dal

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	databaseModel "github.com/coze-dev/coze-studio/backend/crossdomain/database/model"
	"github.com/coze-dev/coze-studio/backend/domain/memory/database/entity"
	"github.com/coze-dev/coze-studio/backend/domain/memory/database/internal/dal/query"
)

func TestOnlineDatabaseUpdateWithTXExecutesSingleUpdate(t *testing.T) {
	ctx := context.Background()

	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer mockDB.Close()

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      mockDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	assert.NoError(t, err)

	updateCount := 0
	err = db.Callback().Update().Before("gorm:update").Register("test:count_online_database_updates", func(*gorm.DB) {
		updateCount++
	})
	assert.NoError(t, err)

	dao := &OlineImpl{query: query.Use(db)}
	database := &entity.Database{
		ID:             123,
		AppID:          456,
		TableName:      "table_name",
		TableDesc:      "table_desc",
		IconURI:        "icon_uri",
		PromptDisabled: true,
		RwMode:         2,
		FieldList: []*databaseModel.FieldItem{
			{Name: "field_1", AlterID: 1, PhysicalName: "f_1"},
		},
	}

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `online_database_info` SET").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	tx := query.Use(db).Begin()
	assert.NoError(t, tx.Error)

	updated, err := dao.UpdateWithTX(ctx, tx, database)
	assert.NoError(t, err)
	assert.NotNil(t, updated)
	assert.Equal(t, int64(123), updated.ID)
	assert.NotZero(t, updated.UpdatedAtMs)

	assert.NoError(t, tx.Commit())
	assert.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, 1, updateCount, "expected a single UPDATE statement")
}
