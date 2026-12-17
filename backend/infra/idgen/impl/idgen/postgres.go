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

package idgen

import (
	"context"
	"fmt"
	"sync"

	"gorm.io/gorm"

	"github.com/coze-dev/coze-studio/backend/infra/idgen"
	ormpostgres "github.com/coze-dev/coze-studio/backend/infra/orm/impl/postgres"
)

// NewPostgres creates a segment-based (Leaf style) ID generator backed by the
// sys_id_segment table. Each instance caches an in-memory id segment and
// allocates the next range atomically via UPDATE ... RETURNING, so multiple
// instances never hand out duplicate IDs.
func NewPostgres(db *gorm.DB, bizTag string) (idgen.IDGenerator, error) {
	if db == nil {
		opened, err := ormpostgres.New()
		if err != nil {
			return nil, fmt.Errorf("[idgen-postgres] open db failed: %w", err)
		}
		db = opened
	}
	if bizTag == "" {
		bizTag = "global"
	}
	return &pgIDGen{db: db, bizTag: bizTag}, nil
}

type pgIDGen struct {
	db     *gorm.DB
	bizTag string

	mu  sync.Mutex
	cur int64
	max int64
}

type segmentRange struct {
	SegStart int64 `gorm:"column:seg_start"`
	SegEnd   int64 `gorm:"column:seg_end"`
}

func (g *pgIDGen) allocate(ctx context.Context) error {
	var seg segmentRange
	res := g.db.WithContext(ctx).Raw(`
		UPDATE sys_id_segment
		SET max_id = max_id + step, updated_at = NOW()
		WHERE biz_tag = ?
		RETURNING max_id - step + 1 AS seg_start, max_id AS seg_end
	`, g.bizTag).Scan(&seg)
	if res.Error != nil {
		return fmt.Errorf("[idgen-postgres] allocate segment failed: %w", res.Error)
	}
	if seg.SegEnd == 0 {
		return fmt.Errorf("[idgen-postgres] biz_tag %q not found in sys_id_segment", g.bizTag)
	}
	g.cur = seg.SegStart - 1
	g.max = seg.SegEnd
	return nil
}

func (g *pgIDGen) GenID(ctx context.Context) (int64, error) {
	ids, err := g.GenMultiIDs(ctx, 1)
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

func (g *pgIDGen) GenMultiIDs(ctx context.Context, counts int) ([]int64, error) {
	if counts <= 0 {
		return []int64{}, nil
	}
	out := make([]int64, 0, counts)
	g.mu.Lock()
	defer g.mu.Unlock()
	for len(out) < counts {
		if g.cur >= g.max {
			if err := g.allocate(ctx); err != nil {
				return nil, err
			}
		}
		avail := g.max - g.cur
		need := int64(counts - len(out))
		take := avail
		if take > need {
			take = need
		}
		for i := int64(0); i < take; i++ {
			g.cur++
			out = append(out, g.cur)
		}
	}
	return out, nil
}

var _ idgen.IDGenerator = (*pgIDGen)(nil)
