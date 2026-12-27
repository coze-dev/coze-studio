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

package internal

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	crossmessage "github.com/coze-dev/coze-studio/backend/crossdomain/message"
	"github.com/coze-dev/coze-studio/backend/crossdomain/message/messagemock"
	msgModel "github.com/coze-dev/coze-studio/backend/crossdomain/message/model"
	"github.com/coze-dev/coze-studio/backend/domain/conversation/agentrun/entity"
	msgEntity "github.com/coze-dev/coze-studio/backend/domain/conversation/message/entity"
)

func TestPreCreateAnswerKeepsBotStateExt(t *testing.T) {
	tests := []struct {
		name string
		ext  map[string]string
	}{
		{
			name: "nil extra",
			ext:  nil,
		},
		{
			name: "existing extra",
			ext:  map[string]string{"foo": "bar"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockMessageSvc := messagemock.NewMockMessage(ctrl)
			origin := crossmessage.DefaultSVC()
			crossmessage.SetDefaultSVC(mockMessageSvc)
			t.Cleanup(func() {
				crossmessage.SetDefaultSVC(origin)
			})

			mockMessageSvc.EXPECT().PreCreate(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, msg *msgModel.Message) (*msgModel.Message, error) {
					return msg, nil
				})

			rt := &AgentRuntime{
				RunMeta: &entity.AgentRunMeta{
					AgentID:        123,
					Name:           "test-agent",
					ConversationID: 456,
					SectionID:      789,
					UserID:         "user-1",
					Ext:            tt.ext,
				},
				RunRecord: &entity.RunRecordMeta{ID: 101},
			}

			msg, err := preCreateAnswer(context.Background(), rt)
			require.NoError(t, err)
			require.NotNil(t, msg)
			require.NotNil(t, msg.Ext)

			stateStr, ok := msg.Ext[string(msgEntity.MessageExtKeyBotState)]
			require.True(t, ok)

			var state msgEntity.BotStateExt
			require.NoError(t, json.Unmarshal([]byte(stateStr), &state))
			assert.Equal(t, "123", state.AgentID)
			assert.Equal(t, "test-agent", state.AgentName)

			if tt.ext != nil {
				assert.Equal(t, "bar", msg.Ext["foo"])
				assert.Equal(t, map[string]string{"foo": "bar"}, tt.ext)
			}
		})
	}
}
