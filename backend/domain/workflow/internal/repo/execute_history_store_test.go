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

package repo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/domain/workflow/entity"
	"github.com/coze-dev/coze-studio/backend/domain/workflow/internal/repo/dal/query"
	cachepostgres "github.com/coze-dev/coze-studio/backend/infra/cache/impl/postgres"
	ormPostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

type ExecuteHistoryStoreSuite struct {
	suite.Suite
	db    *gorm.DB
	store *executeHistoryStoreImpl
}

func (s *ExecuteHistoryStoreSuite) SetupTest() {
	db, err := ormPostgres.New()
	if err != nil {
		s.T().Skipf("postgres unavailable: %v", err)
	}
	s.db = db
	s.store = &executeHistoryStoreImpl{
		query: query.Use(s.db),
		redis: cachepostgres.New(s.db),
	}
}

func (s *ExecuteHistoryStoreSuite) TestNodeExecutionStreaming() {
	ctx := context.Background()
	wfExeID := time.Now().UnixNano()
	nodeExecID := time.Now().UnixNano() + 1
	nodeExecution := &entity.NodeExecution{
		ID:        nodeExecID,
		ExecuteID: wfExeID,
		NodeID:    "54321",
		NodeName:  "Test Node",
		NodeType:  entity.NodeTypeOutputEmitter,
		Status:    entity.NodeRunning,
	}
	s.T().Cleanup(func() {
		s.db.Exec(`DELETE FROM "node_execution" WHERE "execute_id" = ?`, wfExeID)
	})

	// 1. CreateNodeExecution
	err := s.store.CreateNodeExecution(ctx, nodeExecution)
	assert.NoError(s.T(), err)

	// 2. UpdateNodeExecutionStreaming
	streamingOutput := "streaming output"
	nodeExecution.Output = &streamingOutput
	err = s.store.UpdateNodeExecutionStreaming(ctx, nodeExecution)
	assert.NoError(s.T(), err)

	val, err := s.store.redis.Get(ctx, fmt.Sprintf("wf:node_exec:output:%d", nodeExecID)).Result()
	assert.NoError(s.T(), err)
	assert.Equal(s.T(), streamingOutput, val)

	// 3. GetNodeExecutionsByWfExeID
	execs, err := s.store.GetNodeExecutionsByWfExeID(ctx, wfExeID)
	assert.NoError(s.T(), err)
	assert.Len(s.T(), execs, 1)
	if len(execs) == 1 && execs[0].Output != nil {
		assert.Equal(s.T(), streamingOutput, *execs[0].Output)
	}
}

func TestExecuteHistoryStore(t *testing.T) {
	suite.Run(t, new(ExecuteHistoryStoreSuite))
}
