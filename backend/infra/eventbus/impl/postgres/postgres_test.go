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
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/eventbus"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PG_TEST_DSN") == "" && os.Getenv("POSTGRES_DSN") == "" {
		t.Skip("set PG_TEST_DSN or POSTGRES_DSN to run PostgreSQL integration tests")
	}
	db, err := ormpostgres.New()
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	return db
}

type collectingHandler struct {
	mu       sync.Mutex
	bodies   []string
	failLeft int
}

func (h *collectingHandler) HandleMessage(ctx context.Context, msg *eventbus.Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failLeft > 0 {
		h.failLeft--
		return fmt.Errorf("simulated failure")
	}
	h.bodies = append(h.bodies, string(msg.Body))
	return nil
}

func (h *collectingHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.bodies)
}

func (h *collectingHandler) snapshot() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.bodies...)
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", timeout)
}

func TestPostgresEventBusProduceConsume(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("tc_test_topic_%d", suffix)
	group := fmt.Sprintf("tc_test_group_%d", suffix)
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)

	producer, err := NewProducer(db, topic, group)
	if err != nil {
		t.Fatalf("new producer: %v", err)
	}
	if err := producer.Send(ctx, []byte("m1")); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := producer.BatchSend(ctx, [][]byte{[]byte("m2"), []byte("m3")}); err != nil {
		t.Fatalf("batch send: %v", err)
	}

	var pending int64
	if err := db.Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND status = 0", topic).Scan(&pending).Error; err != nil {
		t.Fatalf("count pending: %v", err)
	}
	if pending != 3 {
		t.Fatalf("expected 3 pending rows, got %d", pending)
	}

	handler := &collectingHandler{}
	if err := RegisterConsumer(db, "", topic, group, handler); err != nil {
		t.Fatalf("register consumer: %v", err)
	}
	waitFor(t, 10*time.Second, func() bool { return handler.count() == 3 })

	var done int64
	if err := db.Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND status = 2", topic).Scan(&done).Error; err != nil {
		t.Fatalf("count done: %v", err)
	}
	if done != 3 {
		t.Fatalf("expected 3 done rows, got %d", done)
	}
	got := map[string]bool{}
	for _, b := range handler.snapshot() {
		got[b] = true
	}
	for _, want := range []string{"m1", "m2", "m3"} {
		if !got[want] {
			t.Fatalf("missing message %s in %v", want, got)
		}
	}
}

func TestPostgresEventBusRetryAndDeadLetter(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	t.Setenv("EVENT_QUEUE_MAX_RETRIES", "2")
	t.Setenv("EVENT_QUEUE_POLL_MS", "100")

	// 1) retry then success
	topic := fmt.Sprintf("tc_retry_topic_%d", suffix)
	group := fmt.Sprintf("tc_retry_group_%d", suffix)
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)
	producer, err := NewProducer(db, topic, group)
	if err != nil {
		t.Fatalf("new producer: %v", err)
	}
	if err := producer.Send(ctx, []byte("retry-me")); err != nil {
		t.Fatalf("send: %v", err)
	}
	h := &collectingHandler{failLeft: 1}
	if err := RegisterConsumer(db, "", topic, group, h); err != nil {
		t.Fatalf("register consumer: %v", err)
	}
	waitFor(t, 10*time.Second, func() bool { return h.count() == 1 })
	// Wait for the final DONE state: the row may briefly be PROCESSING (status=1)
	// if the consumer already re-claimed the retried message when we poll.
	waitFor(t, 10*time.Second, func() bool {
		var st, rt int
		db.Raw("SELECT status, retry_count FROM sys_event_queue WHERE topic = ?", topic).Row().Scan(&st, &rt)
		return st == 2 && rt == 1
	})

	// 2) always fail -> dead letter status=3 after max_retries
	topic2 := fmt.Sprintf("tc_dead_topic_%d", suffix)
	group2 := fmt.Sprintf("tc_dead_group_%d", suffix)
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic2)
	producer2, err := NewProducer(db, topic2, group2)
	if err != nil {
		t.Fatalf("new producer2: %v", err)
	}
	if err := producer2.Send(ctx, []byte("dead-me")); err != nil {
		t.Fatalf("send2: %v", err)
	}
	h2 := &collectingHandler{failLeft: 100}
	if err := RegisterConsumer(db, "", topic2, group2, h2); err != nil {
		t.Fatalf("register consumer2: %v", err)
	}
	waitFor(t, 10*time.Second, func() bool {
		var st, rt int
		db.Raw("SELECT status, retry_count FROM sys_event_queue WHERE topic = ?", topic2).Row().Scan(&st, &rt)
		return st == 3 && rt == 2
	})
}

func TestPostgresEventBusConcurrentConsumers(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("tc_conc_topic_%d", suffix)
	group := fmt.Sprintf("tc_conc_group_%d", suffix)
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)
	t.Setenv("EVENT_QUEUE_POLL_MS", "100")

	producer, err := NewProducer(db, topic, group)
	if err != nil {
		t.Fatalf("new producer: %v", err)
	}
	const total = 30
	bodies := make([][]byte, 0, total)
	for i := 0; i < total; i++ {
		bodies = append(bodies, []byte(fmt.Sprintf("msg-%d", i)))
	}
	if err := producer.BatchSend(ctx, bodies); err != nil {
		t.Fatalf("batch send: %v", err)
	}

	handlerA := &collectingHandler{}
	handlerB := &collectingHandler{}
	// Two consumers in the same process simulate two instances sharing the queue.
	if err := RegisterConsumer(db, "", topic, group, handlerA); err != nil {
		t.Fatalf("register consumer A: %v", err)
	}
	if err := RegisterConsumer(db, "", topic, group, handlerB); err != nil {
		t.Fatalf("register consumer B: %v", err)
	}
	waitFor(t, 15*time.Second, func() bool { return handlerA.count()+handlerB.count() == total })

	seen := map[string]int{}
	for _, b := range append(handlerA.snapshot(), handlerB.snapshot()...) {
		seen[b]++
	}
	if len(seen) != total {
		t.Fatalf("expected %d unique messages, got %d", total, len(seen))
	}
	for msg, n := range seen {
		if n != 1 {
			t.Fatalf("message %s consumed %d times", msg, n)
		}
	}
	var done int64
	db.Raw("SELECT COUNT(*) FROM sys_event_queue WHERE topic = ? AND status = 2", topic).Scan(&done)
	if done != total {
		t.Fatalf("expected %d done rows, got %d", total, done)
	}
}

func TestPostgresEventBusReclaimExpiredLease(t *testing.T) {
	db := openTestDB(t)
	suffix := time.Now().UnixNano()
	topic := fmt.Sprintf("tc_lease_topic_%d", suffix)
	group := fmt.Sprintf("tc_lease_group_%d", suffix)
	defer db.Exec("DELETE FROM sys_event_queue WHERE topic = ?", topic)
	t.Setenv("EVENT_QUEUE_POLL_MS", "100")

	// Simulate a crashed consumer: status=1 with expired lease.
	if err := db.Exec(`INSERT INTO sys_event_queue (topic, consumer_group, payload, status, max_retries, locked_until)
		VALUES (?, ?, ?, 1, 5, NOW() - INTERVAL '10 seconds')`, topic, group, []byte("lease-expired")).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}
	h := &collectingHandler{}
	if err := RegisterConsumer(db, "", topic, group, h); err != nil {
		t.Fatalf("register consumer: %v", err)
	}
	waitFor(t, 10*time.Second, func() bool { return h.count() == 1 })
	var status int
	db.Raw("SELECT status FROM sys_event_queue WHERE topic = ?", topic).Row().Scan(&status)
	if status != 2 {
		t.Fatalf("expected reclaimed message to be done, got status=%d", status)
	}
}
