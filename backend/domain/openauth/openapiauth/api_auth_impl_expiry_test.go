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

package openapiauth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/coze-dev/coze-studio/backend/domain/openauth/openapiauth/entity"
	"github.com/coze-dev/coze-studio/backend/domain/openauth/openapiauth/internal/dal/model"
	"github.com/coze-dev/coze-studio/backend/internal/mock/infra/orm"
)

func TestIsAPIKeyActive(t *testing.T) {
	now := time.Now().Unix()
	cases := []struct {
		name string
		key  *model.APIKey
		want bool
	}{
		{
			name: "nil key",
			key:  nil,
			want: false,
		},
		{
			name: "active key",
			key:  &model.APIKey{Status: 0, ExpiredAt: now + 60},
			want: true,
		},
		{
			name: "key expiring at current second",
			key:  &model.APIKey{Status: 0, ExpiredAt: now},
			want: true,
		},
		{
			name: "expired key",
			key:  &model.APIKey{Status: 0, ExpiredAt: now - 1},
			want: false,
		},
		{
			name: "key that never expires",
			key:  &model.APIKey{Status: 0, ExpiredAt: -1},
			want: true,
		},
		{
			name: "deleted key",
			key:  &model.APIKey{Status: 1, ExpiredAt: now + 60},
			want: false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, isAPIKeyActive(c.key, now))
		})
	}
}

func TestApiAuthImpl_CheckPermission_KeyValidity(t *testing.T) {
	ctx := context.Background()
	now := time.Now().Unix()

	mockDBGen := orm.NewMockDB()
	mockDBGen.AddTable(&model.APIKey{}).AddRows(
		&model.APIKey{
			ID:        10000000001,
			Name:      "active",
			APIKey:    "active-key-hash",
			Status:    0,
			UserID:    666666,
			ExpiredAt: now + 3600,
		},
		&model.APIKey{
			ID:        10000000002,
			Name:      "expired",
			APIKey:    "expired-key-hash",
			Status:    0,
			UserID:    666666,
			ExpiredAt: now - 3600,
		},
		&model.APIKey{
			ID:        10000000003,
			Name:      "permanent",
			APIKey:    "permanent-key-hash",
			Status:    0,
			UserID:    666666,
			ExpiredAt: -1,
		},
		&model.APIKey{
			ID:        10000000004,
			Name:      "deleted",
			APIKey:    "deleted-key-hash",
			Status:    1,
			UserID:    666666,
			ExpiredAt: now + 3600,
		},
	)

	mockDB, err := mockDBGen.DB()
	assert.NoError(t, err)
	apiAuth := NewService(&Components{DB: mockDB})

	t.Run("active key is accepted", func(t *testing.T) {
		apiKey, err := apiAuth.CheckPermission(ctx, &entity.CheckPermission{ApiKey: "active-key-hash"})
		assert.NoError(t, err)
		assert.NotNil(t, apiKey)
		assert.Equal(t, int64(10000000001), apiKey.ID)
		assert.Equal(t, "active", apiKey.Name)
	})

	t.Run("expired key is rejected", func(t *testing.T) {
		apiKey, err := apiAuth.CheckPermission(ctx, &entity.CheckPermission{ApiKey: "expired-key-hash"})
		assert.NoError(t, err)
		assert.Nil(t, apiKey)
	})

	t.Run("permanent key is accepted", func(t *testing.T) {
		apiKey, err := apiAuth.CheckPermission(ctx, &entity.CheckPermission{ApiKey: "permanent-key-hash"})
		assert.NoError(t, err)
		assert.NotNil(t, apiKey)
		assert.Equal(t, int64(10000000003), apiKey.ID)
	})

	t.Run("deleted key is rejected", func(t *testing.T) {
		apiKey, err := apiAuth.CheckPermission(ctx, &entity.CheckPermission{ApiKey: "deleted-key-hash"})
		assert.NoError(t, err)
		assert.Nil(t, apiKey)
	})
}
