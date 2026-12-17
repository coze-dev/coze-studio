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

package service

import (
	"context"
	"os"
	"strconv"
	"time"

	"github.com/coze-dev/coze-studio/backend/pkg/logs"
	"github.com/coze-dev/coze-studio/backend/pkg/safego"
)

// Search index writes are performed synchronously by PublishProject /
// PublishResources and only fall back to the event queue on failure. As a
// safety net, reconcileMissingRows periodically restores rows that were missed
// entirely (e.g. handler and enqueue both failed) and removes rows whose
// source record was deleted. Existing rows are never overwritten here, so a
// delayed reconcile can never revert newer renames/updates.
func StartReconcile(ctx context.Context) {
	minutes := 10
	if v := os.Getenv("SEARCH_RECONCILE_INTERVAL_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			minutes = n
		}
	}
	if minutes <= 0 {
		return
	}
	interval := time.Duration(minutes) * time.Minute
	safego.Go(ctx, func() {
		reconcileOnce(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reconcileOnce(ctx)
			}
		}
	})
}

func reconcileOnce(ctx context.Context) {
	db, err := pgDefaultDB()
	if err != nil {
		logs.Warnf("[search-reconcile] get db failed: %v", err)
		return
	}
	stmts := []string{
		// Missing agent projects.
		`INSERT INTO project_draft
			(id, type, status, name, space_id, owner_id, has_published,
			 create_time_ms, update_time_ms, publish_time_ms, updated_at)
		 SELECT d.agent_id, 1, 1, d.name, d.space_id, d.creator_id,
		        CASE WHEN EXISTS (SELECT 1 FROM single_agent_publish p WHERE p.agent_id = d.agent_id) THEN 1 ELSE 0 END,
		        d.created_at, d.updated_at,
		        COALESCE((SELECT MAX(p.publish_time) FROM single_agent_publish p WHERE p.agent_id = d.agent_id), 0),
		        NOW()
		 FROM single_agent_draft d
		 WHERE d.deleted_at IS NULL AND d.agent_id > 0
		 ON CONFLICT (id) DO NOTHING`,
		// Missing app projects.
		`INSERT INTO project_draft
			(id, type, status, name, space_id, owner_id, has_published,
			 create_time_ms, update_time_ms, publish_time_ms, updated_at)
		 SELECT d.id, 2, 1, d.name, d.space_id, d.owner_id,
		        CASE WHEN EXISTS (SELECT 1 FROM app_release_record r WHERE r.app_id = d.id) THEN 1 ELSE 0 END,
		        d.created_at, d.updated_at,
		        COALESCE((SELECT MAX(r.publish_at) FROM app_release_record r WHERE r.app_id = d.id), 0),
		        NOW()
		 FROM app_draft d
		 WHERE d.deleted_at IS NULL
		 ON CONFLICT (id) DO NOTHING`,
		// Orphan projects (missed delete events).
		`DELETE FROM project_draft pd
		 WHERE pd.type = 1
		   AND NOT EXISTS (SELECT 1 FROM single_agent_draft d WHERE d.agent_id = pd.id AND d.deleted_at IS NULL)`,
		`DELETE FROM project_draft pd
		 WHERE pd.type = 2
		   AND NOT EXISTS (SELECT 1 FROM app_draft d WHERE d.id = pd.id AND d.deleted_at IS NULL)`,
		// Missing knowledge resources (ResType_Knowledge = 4).
		`INSERT INTO coze_resource
			(res_id, res_type, res_sub_type, name, owner_id, space_id, app_id,
			 publish_status, publish_time_ms, create_time_ms, update_time_ms, updated_at)
		 SELECT k.id, 4, k.format_type, k.name, k.creator_id, k.space_id, k.app_id,
		        2, k.created_at, k.created_at, k.updated_at, NOW()
		 FROM knowledge k
		 WHERE k.deleted_at IS NULL
		 ON CONFLICT (res_id) DO NOTHING`,
		// Orphan knowledge resources.
		`DELETE FROM coze_resource r
		 WHERE r.res_type = 4
		   AND NOT EXISTS (SELECT 1 FROM knowledge k WHERE k.id = r.res_id AND k.deleted_at IS NULL)`,
	}
	for i, s := range stmts {
		res := db.WithContext(ctx).Exec(s)
		if res.Error != nil {
			logs.Warnf("[search-reconcile] statement %d failed: %v", i, res.Error)
			continue
		}
		if res.RowsAffected > 0 {
			logs.Infof("[search-reconcile] statement %d repaired %d rows", i, res.RowsAffected)
		}
	}
}
