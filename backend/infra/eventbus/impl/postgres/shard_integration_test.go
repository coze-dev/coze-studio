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

package postgres

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/coze-dev/coze-studio/backend/infra/eventbus"
)

type recordingHandler struct {
	mu   sync.Mutex
	seen map[string][]string
}

func (h *recordingHandler) HandleMessage(ctx context.Context, msg *eventbus.Message) error {
	key, seq, _ := strings.Cut(string(msg.Body), ":")
	time.Sleep(40 * time.Millisecond)
	h.mu.Lock()
	h.seen[key] = append(h.seen[key], seq)
	h.mu.Unlock()
	return nil
}

func TestShardingOrderIntegration(t *testing.T) {
	dsn := os.Getenv("EVENT_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("EVENT_QUEUE_TEST_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	topic := fmt.Sprintf("test_shard_%d", time.Now().UnixNano())
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)

	// interleave two keys: A:1, B:1, A:2, B:2, A:3, B:3
	for _, body := range []string{"A:1", "B:1", "A:2", "B:2", "A:3", "B:3"} {
		if err := db.Exec(`INSERT INTO sys_event_queue (topic, consumer_group, payload, sharding_key, status, max_retries)
			VALUES (?, 'test', ?, ?, 0, 5)`, topic, []byte(body), string(body[0])).Error; err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	h := &recordingHandler{seen: map[string][]string{}}
	c := &pgConsumer{
		db: db, topic: topic, group: "test", handler: h,
		lease: 30 * time.Second, period: time.Second, workers: 1, wakeCh: make(chan struct{}),
	}
	ctx := context.Background()
	var wg sync.WaitGroup
	deadline := time.Now().Add(5 * time.Second)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				processed, _ := c.consumeOne(ctx)
				if !processed {
					var pending int64
					db.Raw("SELECT count(*) FROM sys_event_queue WHERE topic = ? AND status IN (0,1)", topic).Scan(&pending)
					if pending == 0 {
						return
					}
					time.Sleep(15 * time.Millisecond)
				}
			}
		}()
	}
	wg.Wait()
	for _, key := range []string{"A", "B"} {
		got := h.seen[key]
		want := []string{"1", "2", "3"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("key %s order = %v, want %v", key, got, want)
		}
	}
	var done int64
	db.Raw("SELECT count(*) FROM sys_event_queue WHERE topic = ? AND status = 2", topic).Scan(&done)
	if done != 6 {
		t.Fatalf("done = %d, want 6", done)
	}
}

func TestProducerShardingKeyIntegration(t *testing.T) {
	dsn := os.Getenv("EVENT_QUEUE_TEST_DSN")
	if dsn == "" {
		t.Skip("EVENT_QUEUE_TEST_DSN not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	topic := fmt.Sprintf("test_prod_%d", time.Now().UnixNano())
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)
	p, err := NewProducerWithRetries(db, topic, "test", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Send(context.Background(), []byte("hello"), eventbus.WithShardingKey("shard-42")); err != nil {
		t.Fatal(err)
	}
	var row struct {
		ShardingKey string
		MaxRetries  int
		Status      int
	}
	if err := db.Raw("SELECT sharding_key, max_retries, status FROM sys_event_queue WHERE topic = ?", topic).Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ShardingKey != "shard-42" || row.MaxRetries != 2 || row.Status != 0 {
		t.Fatalf("unexpected row: %+v", row)
	}
}
