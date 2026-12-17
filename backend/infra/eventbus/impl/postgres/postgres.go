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

// Package postgres implements the eventbus Producer/ConsumerService on top of
// the PostgreSQL sys_event_queue table. It replaces external MQ brokers
// (NSQ/RocketMQ/Kafka/Pulsar/NATS) and is safe for multi-instance consumers by
// using short transactions with SELECT ... FOR UPDATE SKIP LOCKED leases, plus
// LISTEN/NOTIFY for low latency and a 2-second polling fallback.
//
// Ordering: messages carrying a sharding key are processed strictly in id order
// per (topic, consumer_group, sharding_key). Concurrent workers may process
// different keys in parallel, while claims of the same topic/group are
// serialized with a transaction-scoped advisory lock so fast claims cannot
// overtake an in-flight message of the same key.
package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/eventbus"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
	"github.com/coze-dev/coze-studio/backend/pkg/envkey"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
	"github.com/coze-dev/coze-studio/backend/pkg/safego"
)

const (
	defaultMaxRetries = 5
	defaultLeaseSecs  = 300 // 5 minutes
	defaultPollPeriod = 2 * time.Second
	defaultWorkers    = 4
	notifyChannelPref = "coze_event_"
)

var (
	defaultDBMu sync.RWMutex
	defaultDB   *gorm.DB
	cleanupOnce sync.Once
)

// SetDefaultDB injects the shared *gorm.DB used by producers and consumers in
// PostgreSQL mode. It is called once by appinfra.Init after DB initialization.
func SetDefaultDB(db *gorm.DB) {
	defaultDBMu.Lock()
	defaultDB = db
	defaultDBMu.Unlock()
}

// DefaultDB returns the injected DB, or lazily opens one from POSTGRES_* env.
func DefaultDB() *gorm.DB {
	defaultDBMu.RLock()
	db := defaultDB
	defaultDBMu.RUnlock()
	if db != nil {
		return db
	}
	opened, err := ormpostgres.New()
	if err != nil {
		logs.Errorf("[eventbus-postgres] lazy open db failed: %v", err)
		return nil
	}
	defaultDBMu.Lock()
	if defaultDB == nil {
		defaultDB = opened
	}
	db = defaultDB
	defaultDBMu.Unlock()
	return db
}

type pgProducer struct {
	db         *gorm.DB
	topic      string
	group      string
	maxRetries int
}

// NewProducer creates a task-queue backed Producer scoped to a topic using the
// global retry setting.
func NewProducer(db *gorm.DB, topic, group string) (eventbus.Producer, error) {
	return NewProducerWithRetries(db, topic, group, 0)
}

// NewProducerWithRetries creates a producer with a per-topic max retry count.
// A non-positive retries value falls back to EVENT_QUEUE_MAX_RETRIES.
func NewProducerWithRetries(db *gorm.DB, topic, group string, retries int) (eventbus.Producer, error) {
	if db == nil {
		db = DefaultDB()
	}
	if db == nil {
		return nil, fmt.Errorf("postgres producer: db is nil")
	}
	if topic == "" {
		return nil, fmt.Errorf("postgres producer: topic is empty")
	}
	if retries <= 0 {
		retries = envkey.GetIntD("EVENT_QUEUE_MAX_RETRIES", defaultMaxRetries)
	}
	if retries <= 0 {
		retries = defaultMaxRetries
	}
	return &pgProducer{
		db:         db,
		topic:      topic,
		group:      group,
		maxRetries: retries,
	}, nil
}

func parseSendOpts(opts []eventbus.SendOpt) *eventbus.SendOption {
	o := &eventbus.SendOption{}
	for _, fn := range opts {
		if fn != nil {
			fn(o)
		}
	}
	return o
}

func shardingKey(opts []eventbus.SendOpt) string {
	o := parseSendOpts(opts)
	if o.ShardingKey == nil {
		return ""
	}
	k := strings.TrimSpace(*o.ShardingKey)
	if len(k) > 128 {
		k = k[:128]
	}
	return k
}

func (p *pgProducer) Send(ctx context.Context, body []byte, opts ...eventbus.SendOpt) error {
	_, err := p.enqueue(ctx, [][]byte{body}, shardingKey(opts))
	return err
}

func (p *pgProducer) BatchSend(ctx context.Context, bodyArr [][]byte, opts ...eventbus.SendOpt) error {
	if len(bodyArr) == 0 {
		return nil
	}
	_, err := p.enqueue(ctx, bodyArr, shardingKey(opts))
	return err
}

func (p *pgProducer) enqueue(ctx context.Context, bodies [][]byte, shardKey string) (int64, error) {
	if len(bodies) == 0 {
		return 0, nil
	}
	// $1 topic, $2 group, $3 sharding_key, $4 max_retries, payloads start at $5.
	args := make([]interface{}, 0, len(bodies)+4)
	args = append(args, p.topic, p.group, shardKey, p.maxRetries)
	placeholders := make([]string, 0, len(bodies))
	for _, body := range bodies {
		if body == nil {
			body = []byte{}
		}
		args = append(args, body)
		placeholders = append(placeholders, fmt.Sprintf("($1, $2, $%d, $3, 0, $4)", len(args)))
	}
	query := fmt.Sprintf(`INSERT INTO sys_event_queue
		(topic, consumer_group, payload, sharding_key, status, max_retries)
		VALUES %s RETURNING id`, strings.Join(placeholders, ", "))

	var lastID int64
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rows, err := tx.Raw(query, args...).Rows()
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			lastID = id
		}
		if err := rows.Err(); err != nil {
			return err
		}
		// NOTIFY is delivered only if this transaction commits, so the whole
		// enqueue stays a single round trip/transaction.
		if err := tx.Exec("SELECT pg_notify(?, ?)", notifyChannel(p.topic),
			strconv.FormatInt(lastID, 10)).Error; err != nil {
			// NOTIFY failure is not fatal: consumers still poll every 2 seconds.
			logs.CtxWarnf(ctx, "[eventbus-postgres] pg_notify failed, topic=%s err=%v", p.topic, err)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("[eventbus-postgres] enqueue failed: %w", err)
	}
	return lastID, nil
}

// RegisterConsumer starts a consumer for (topic, group). Multiple workers are
// started per instance (EVENT_QUEUE_CONCURRENCY), processing different sharding
// keys in parallel while preserving per-key ordering.
func RegisterConsumer(db *gorm.DB, nameServer, topic, group string, consumerHandler eventbus.ConsumerHandler, opts ...eventbus.ConsumerOpt) error {
	if db == nil {
		db = DefaultDB()
	}
	if db == nil {
		return fmt.Errorf("postgres consumer: db is nil")
	}
	if topic == "" {
		return fmt.Errorf("postgres consumer: topic is empty")
	}
	if group == "" {
		return fmt.Errorf("postgres consumer: group is empty")
	}
	if consumerHandler == nil {
		return fmt.Errorf("postgres consumer: handler is nil")
	}

	workers := envkey.GetIntD("EVENT_QUEUE_CONCURRENCY", defaultWorkers)
	if workers <= 0 {
		workers = defaultWorkers
	}
	c := &pgConsumer{
		db:      db,
		topic:   topic,
		group:   group,
		handler: consumerHandler,
		lease:   time.Duration(envkey.GetIntD("EVENT_QUEUE_LEASE_SECONDS", defaultLeaseSecs)) * time.Second,
		period:  time.Duration(envkey.GetIntD("EVENT_QUEUE_POLL_MS", int(defaultPollPeriod/time.Millisecond))) * time.Millisecond,
		workers: workers,
		wakeCh:  make(chan struct{}),
	}
	if c.period <= 0 {
		c.period = defaultPollPeriod
	}
	startCleanup(db)
	c.Start(context.Background())
	return nil
}

type pgConsumer struct {
	db      *gorm.DB
	topic   string
	group   string
	lease   time.Duration
	period  time.Duration
	workers int
	handler eventbus.ConsumerHandler

	wakeMu sync.Mutex
	wakeCh chan struct{}
}

func (c *pgConsumer) broadcast() {
	c.wakeMu.Lock()
	close(c.wakeCh)
	c.wakeCh = make(chan struct{})
	c.wakeMu.Unlock()
}

func (c *pgConsumer) wakeChan() <-chan struct{} {
	c.wakeMu.Lock()
	ch := c.wakeCh
	c.wakeMu.Unlock()
	return ch
}

func (c *pgConsumer) Start(ctx context.Context) {
	safego.Go(ctx, func() {
		c.listenLoop(ctx)
	})
	for i := 0; i < c.workers; i++ {
		safego.Go(ctx, func() {
			c.workerLoop(ctx)
		})
	}
}

// listenLoop maintains a dedicated pgx connection issuing LISTEN. It only acts
// as a latency optimization; workers still poll every c.period even if LISTEN
// is unavailable.
func (c *pgConsumer) listenLoop(ctx context.Context) {
	channel := notifyChannel(c.topic)
	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := pgx.Connect(ctx, ormpostgres.BuildDSN())
		if err != nil {
			logs.Warnf("[eventbus-postgres] listen connect failed, topic=%s err=%v", c.topic, err)
			if !sleepCtx(ctx, 5*time.Second) {
				return
			}
			continue
		}
		if _, err := conn.Exec(ctx, "LISTEN "+quoteIdent(channel)); err != nil {
			logs.Warnf("[eventbus-postgres] LISTEN failed, channel=%s err=%v", channel, err)
			_ = conn.Close(ctx)
			if !sleepCtx(ctx, 5*time.Second) {
				return
			}
			continue
		}
		// Wake workers once right after (re)subscribing in case events arrived
		// while the listener was disconnected.
		c.broadcast()
		for {
			if ctx.Err() != nil {
				_ = conn.Close(ctx)
				return
			}
			_, err := conn.WaitForNotification(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logs.Warnf("[eventbus-postgres] wait notification failed, channel=%s err=%v", channel, err)
				}
				_ = conn.Close(ctx)
				break
			}
			c.broadcast()
		}
		if !sleepCtx(ctx, time.Second) {
			return
		}
	}
}

func (c *pgConsumer) workerLoop(ctx context.Context) {
	ticker := time.NewTicker(c.period)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		c.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-c.wakeChan():
		case <-ticker.C:
		}
	}
}

func (c *pgConsumer) drain(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		processed, more := c.consumeOne(ctx)
		if !processed || !more {
			return
		}
	}
}

type claimedEvent struct {
	ID          int64  `gorm:"column:id"`
	Payload     []byte `gorm:"column:payload"`
	RetryCount  int    `gorm:"column:retry_count"`
	MaxRetries  int    `gorm:"column:max_retries"`
	ShardingKey string `gorm:"column:sharding_key"`
}

// consumeOne claims a single message in a short transaction, releases the
// transaction, then runs the handler. Returns (processed, hasMore).
func (c *pgConsumer) consumeOne(ctx context.Context) (bool, bool) {
	var ev claimedEvent
	leaseSec := int(c.lease / time.Second)
	if leaseSec <= 0 {
		leaseSec = defaultLeaseSecs
	}
	err := c.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize claims for this topic/group. The transaction is very short
		// (one UPDATE), and the lock ensures two workers can never claim two
		// consecutive messages of the same sharding key at the same time.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))",
			c.topic+":"+c.group).Error; err != nil {
			return err
		}
		return tx.Raw(`
			WITH c AS (
				SELECT q.id FROM sys_event_queue q
				WHERE q.topic = ? AND q.consumer_group = ?
				  AND (
				        (q.status = 0 AND (q.locked_until IS NULL OR q.locked_until <= NOW()))
				     OR (q.status = 1 AND q.locked_until IS NOT NULL AND q.locked_until < NOW())
				  )
				  AND (
				        q.sharding_key = ''
				     OR (
				          NOT EXISTS (
				            SELECT 1 FROM sys_event_queue p
				            WHERE p.topic = q.topic AND p.consumer_group = q.consumer_group
				              AND p.sharding_key = q.sharding_key
				              AND p.id < q.id AND p.status IN (0, 1)
				          )
				          AND NOT EXISTS (
				            SELECT 1 FROM sys_event_queue p2
				            WHERE p2.topic = q.topic AND p2.consumer_group = q.consumer_group
				              AND p2.sharding_key = q.sharding_key
				              AND p2.id <> q.id AND p2.status = 1 AND p2.locked_until >= NOW()
				          )
				        )
				  )
				ORDER BY q.id
				LIMIT 1
				FOR UPDATE SKIP LOCKED
			)
			UPDATE sys_event_queue q
			SET status = 1,
			    locked_until = NOW() + ($3 * INTERVAL '1 second'),
			    updated_at = NOW()
			FROM c
			WHERE q.id = c.id
			RETURNING q.id, q.payload, q.retry_count, q.max_retries, q.sharding_key
		`, c.topic, c.group, leaseSec).Scan(&ev).Error
	})
	if err != nil {
		logs.Errorf("[eventbus-postgres] claim failed, topic=%s group=%s err=%v", c.topic, c.group, err)
		return false, false
	}
	if ev.ID == 0 {
		return false, false
	}

	msg := &eventbus.Message{Topic: c.topic, Group: c.group, Body: ev.Payload}
	handleErr := c.handler.HandleMessage(ctx, msg)
	if handleErr != nil {
		nextRetry := ev.RetryCount + 1
		if nextRetry >= ev.MaxRetries {
			if err := c.db.WithContext(ctx).Exec(`
				UPDATE sys_event_queue
				SET retry_count = retry_count + 1,
				    status = 3,
				    locked_until = NULL,
				    updated_at = NOW()
				WHERE id = ?
			`, ev.ID).Error; err != nil {
				logs.Errorf("[eventbus-postgres] mark dead failed, id=%d err=%v", ev.ID, err)
			}
			logs.Errorf("[eventbus-postgres] message dead-lettered, topic=%s group=%s id=%d retry=%d shard=%s err=%v",
				c.topic, c.group, ev.ID, nextRetry, ev.ShardingKey, handleErr)
			return true, true
		}
		delaySec := 1 << min(nextRetry, 6)
		if delaySec > 60 {
			delaySec = 60
		}
		if err := c.db.WithContext(ctx).Exec(`
			UPDATE sys_event_queue
			SET retry_count = retry_count + 1,
			    status = 0,
			    locked_until = NOW() + (? * INTERVAL '1 second'),
			    updated_at = NOW()
			WHERE id = ?
		`, delaySec, ev.ID).Error; err != nil {
			logs.Errorf("[eventbus-postgres] mark retry failed, id=%d err=%v", ev.ID, err)
		}
		logs.Warnf("[eventbus-postgres] handle message failed, topic=%s group=%s id=%d retry=%d backoff=%ds shard=%s err=%v",
			c.topic, c.group, ev.ID, nextRetry, delaySec, ev.ShardingKey, handleErr)
		return true, true
	}
	if err := c.db.WithContext(ctx).Exec(`
		UPDATE sys_event_queue
		SET status = 2, locked_until = NULL, updated_at = NOW()
		WHERE id = ?
	`, ev.ID).Error; err != nil {
		logs.Errorf("[eventbus-postgres] mark done failed, id=%d err=%v", ev.ID, err)
	}
	return true, true
}

// startCleanup periodically removes finished (DONE/DEAD) queue rows so the
// table does not grow without bound.
func startCleanup(db *gorm.DB) {
	cleanupOnce.Do(func() {
		retentionHours := envkey.GetIntD("EVENT_QUEUE_RETENTION_HOURS", 168)
		if retentionHours <= 0 {
			retentionHours = 168
		}
		safego.Go(context.Background(), func() {
			clean := func() {
				res := db.Exec(`DELETE FROM sys_event_queue
					WHERE status IN (2, 3) AND updated_at < NOW() - (? * INTERVAL '1 hour')`, retentionHours)
				if res.Error != nil {
					logs.Warnf("[eventbus-postgres] cleanup finished events failed: %v", res.Error)
				} else if res.RowsAffected > 0 {
					logs.Infof("[eventbus-postgres] cleanup removed %d finished events", res.RowsAffected)
				}
			}
			clean()
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				clean()
			}
		})
	})
}

// Helper used in tests to know whether a topic has pending rows.
func notifyChannel(topic string) string {
	var b strings.Builder
	b.WriteString(notifyChannelPref)
	for _, r := range topic {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

var _ eventbus.Producer = (*pgProducer)(nil)
