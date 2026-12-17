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
	"net/url"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/pkg/envkey"
	"github.com/coze-dev/coze-studio/backend/pkg/logs"
)

// BuildDSN builds a PostgreSQL DSN from POSTGRES_* environment variables.
// POSTGRES_DSN takes precedence when set.
func BuildDSN() string {
	if dsn := os.Getenv("POSTGRES_DSN"); dsn != "" {
		return dsn
	}
	host := envkey.GetStringD("POSTGRES_HOST", "127.0.0.1")
	port := envkey.GetStringD("POSTGRES_PORT", "5432")
	user := envkey.GetStringD("POSTGRES_USER", "postgres")
	password := os.Getenv("POSTGRES_PASSWORD")
	database := envkey.GetStringD("POSTGRES_DB", "opencoze")
	sslmode := envkey.GetStringD("POSTGRES_SSLMODE", "disable")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		url.QueryEscape(user), url.QueryEscape(password),
		host, port, url.PathEscape(database), sslmode)
}

func New() (*gorm.DB, error) {
	dsn := BuildDSN()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres open, err: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		logs.Errorf("InitDB. db.DB() fail. err:%v", err)
		return nil, err
	}

	sqlDB.SetMaxIdleConns(envkey.GetIntD("POSTGRES_MAX_IDLE_CONNS", envkey.GetIntD("MYSQL_MAX_IDLE_CONNS", 10)))
	sqlDB.SetMaxOpenConns(envkey.GetIntD("POSTGRES_MAX_OPEN_CONNS", envkey.GetIntD("MYSQL_MAX_OPEN_CONNS", 100)))
	sqlDB.SetConnMaxLifetime(time.Duration(envkey.GetIntD("POSTGRES_CONN_MAX_LIFETIME", envkey.GetIntD("MYSQL_CONN_MAX_LIFETIME", 3600))) * time.Second)
	sqlDB.SetConnMaxIdleTime(time.Duration(envkey.GetIntD("POSTGRES_CONN_MAX_IDLE_TIME", envkey.GetIntD("MYSQL_CONN_MAX_IDLE_TIME", 600))) * time.Second)

	return db, nil
}

// WithAdvisoryLock runs fn while holding a PostgreSQL session-level advisory
// lock, serializing startup initialization across multiple instances.
// The lock is always released on the same dedicated connection.
func WithAdvisoryLock(ctx context.Context, db *gorm.DB, lockKey string, fn func() error) error {
	if db == nil || db.Dialector.Name() != "postgres" {
		return fn()
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB failed: %w", err)
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire dedicated connection failed: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext($1))", lockKey); err != nil {
		return fmt.Errorf("pg_advisory_lock failed: %w", err)
	}
	unlocked := false
	defer func() {
		if unlocked {
			return
		}
		// Use a fresh context so unlock still works if ctx was canceled.
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock(hashtext($1))", lockKey); err != nil {
			logs.Warnf("pg_advisory_unlock(%s) failed: %v", lockKey, err)
			return
		}
	}()

	err = fn()
	unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if _, uerr := conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock(hashtext($1))", lockKey); uerr != nil {
		logs.Warnf("pg_advisory_unlock(%s) failed: %v", lockKey, uerr)
	} else {
		unlocked = true
	}
	cancel()
	return err
}
