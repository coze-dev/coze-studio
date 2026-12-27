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

package database

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	database "github.com/coze-dev/coze-studio/backend/crossdomain/database/model"
	"github.com/coze-dev/coze-studio/backend/pkg/sonic"
)

func TestUpdate_ToCallbackInput(t *testing.T) {
	u := &Update{
		databaseInfoID: 123,
		clauseGroup:    &database.ClauseGroup{},
	}

	cbInput, err := u.ToCallbackInput(context.Background(), map[string]any{
		"__setting_field_456": "hello",
		"__setting_field_789": "world",
		"not_a_field":         "ignored",
	})
	assert.NoError(t, err)

	// Node inputs are recorded on the node-start event through JSON marshaling,
	// so the callback input must survive a marshal/unmarshal round trip.
	bs, err := sonic.MarshalString(cbInput.Input)
	assert.NoError(t, err)

	var got struct {
		DatabaseInfoList []string `json:"databaseInfoList"`
		UpdateParam      struct {
			Condition Condition `json:"condition"`
			FieldInfo []struct {
				FieldID    string `json:"fieldId"`
				FieldValue any    `json:"fieldValue"`
			} `json:"fieldInfo"`
		} `json:"updateParam"`
	}
	assert.NoError(t, sonic.UnmarshalString(bs, &got))
	assert.Equal(t, []string{"123"}, got.DatabaseInfoList)

	fieldValues := make(map[string]any, len(got.UpdateParam.FieldInfo))
	for _, fi := range got.UpdateParam.FieldInfo {
		fieldValues[fi.FieldID] = fi.FieldValue
	}
	assert.Equal(t, map[string]any{
		"456": "hello",
		"789": "world",
	}, fieldValues)
}
