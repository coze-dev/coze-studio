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

package openapiauth_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/coze-dev/coze-studio/backend/domain/openauth/openapiauth/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/domain/openauth/openapiauth/internal/dal/query"
	"github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func TestAPIKeyCRUDWithPostgres(t *testing.T) {
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := postgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	ctx := context.Background()
	q := query.Use(db)

	k := &model.APIKey{
		APIKey:    "pg-it-key-" + time.Now().Format("150405.000000000"),
		Name:      "pg-it",
		Status:    0,
		UserID:    1,
		ExpiredAt: time.Now().Add(time.Hour).Unix(),
		AkType:    0,
	}
	if err := q.APIKey.WithContext(ctx).Create(k); err != nil {
		t.Fatalf("create api key: %v", err)
	}
	defer db.Exec("DELETE FROM api_key WHERE id = ?", k.ID)
	if k.ID == 0 {
		t.Fatal("expected identity id")
	}
	got, err := q.APIKey.WithContext(ctx).Where(q.APIKey.ID.Eq(k.ID)).First()
	if err != nil || got.APIKey != k.APIKey {
		t.Fatalf("query api key: %v %+v", err, got)
	}
}
