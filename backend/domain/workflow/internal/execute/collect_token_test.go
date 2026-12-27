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

package execute

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Regression test: wait() must not hold the usage mutex while blocking on the
// wait group. Streaming callbacks update usage under the same mutex before
// signalling completion, so holding it in wait() deadlocks when streaming
// token usage is still being accumulated.
func TestTokenCollectorWaitWhileStreamingUsage(t *testing.T) {
	tc := newTokenCollector("test", nil)

	// Mirrors OnStart (+1 via add) and OnEndWithStreamOutput (+1 via
	// startStreamCounting).
	tc.add(1)
	tc.startStreamCounting()

	waited := make(chan *model.TokenUsage, 1)
	go func() {
		waited <- tc.wait()
	}()

	// Give wait() time to enter wg.Wait and, in the buggy implementation,
	// acquire the mutex first.
	time.Sleep(50 * time.Millisecond)

	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		tc.addTokenUsage(&model.TokenUsage{
			PromptTokens:     3,
			CompletionTokens: 4,
			TotalTokens:      7,
		})
		tc.finishStreamCounting()
		// Mirrors the deferred wg.Done() in OnEndWithStreamOutput.
		tc.wg.Done()
	}()

	select {
	case usage := <-waited:
		if usage.PromptTokens != 3 || usage.CompletionTokens != 4 || usage.TotalTokens != 7 {
			t.Fatalf("unexpected usage: %+v", usage)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait() deadlocked waiting for streaming token usage")
	}

	select {
	case <-streamDone:
	case <-time.After(2 * time.Second):
		t.Fatal("stream token accounting goroutine did not finish")
	}
}

func TestTokenCollectorWaitWithStreamingCallback(t *testing.T) {
	tc := newTokenCollector("test", nil)
	ctx := context.WithValue(context.Background(), contextKey{}, &Context{TokenCollector: tc})
	info := &callbacks.RunInfo{Component: components.ComponentOfChatModel}

	handler := GetTokenCallbackHandler()
	handler.OnStart(ctx, info, &model.CallbackInput{})

	sr, sw := schema.Pipe[callbacks.CallbackOutput](1)
	handler.OnEndWithStreamOutput(ctx, info, sr)

	waited := make(chan *model.TokenUsage, 1)
	go func() {
		waited <- tc.wait()
	}()

	// Let wait() enter wg.Wait before the streaming callback goroutine records
	// its usage and signals completion.
	time.Sleep(50 * time.Millisecond)

	go func() {
		sw.Send(&model.CallbackOutput{
			TokenUsage: &model.TokenUsage{
				PromptTokens:     5,
				CompletionTokens: 6,
				TotalTokens:      11,
			},
		}, nil)
		sw.Close()
	}()

	select {
	case usage := <-waited:
		if usage.PromptTokens != 5 || usage.CompletionTokens != 6 || usage.TotalTokens != 11 {
			t.Fatalf("unexpected usage: %+v", usage)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait() deadlocked waiting for streaming callback usage")
	}
}

func TestTokenCollectorWaitPropagatesToParent(t *testing.T) {
	root := newTokenCollector("root", nil)
	child := newTokenCollector("child", root)

	child.startStreamCounting()

	waited := make(chan *model.TokenUsage, 1)
	go func() {
		waited <- root.wait()
	}()

	time.Sleep(50 * time.Millisecond)

	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		child.addTokenUsage(&model.TokenUsage{
			PromptTokens:     1,
			CompletionTokens: 2,
			TotalTokens:      3,
		})
		child.finishStreamCounting()
	}()

	select {
	case usage := <-waited:
		if usage.PromptTokens != 1 || usage.CompletionTokens != 2 || usage.TotalTokens != 3 {
			t.Fatalf("unexpected parent usage: %+v", usage)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("parent wait() deadlocked waiting for child streaming token usage")
	}

	select {
	case <-streamDone:
	case <-time.After(2 * time.Second):
		t.Fatal("child stream token accounting goroutine did not finish")
	}
}
