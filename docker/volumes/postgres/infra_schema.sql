-- Newcoze PostgreSQL infrastructure schema
-- Replaces MQ (sys_event_queue), Redis cache (sys_kv_cache), Redis ID generator
-- (sys_id_segment), Milvus + Elasticsearch knowledge index (sys_knowledge_chunks).
-- Default embedding dimension: 1536 (adjust to match the embedding model).

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. MQ replacement: multi-instance safe task queue (SKIP LOCKED + lease timeout re-poll)
CREATE TABLE IF NOT EXISTS sys_event_queue (
    id BIGSERIAL PRIMARY KEY,
    topic VARCHAR(128) NOT NULL,
    consumer_group VARCHAR(128) NOT NULL,
    payload BYTEA NOT NULL,
    sharding_key VARCHAR(128) NOT NULL DEFAULT '',
    status SMALLINT NOT NULL DEFAULT 0, -- 0:PENDING, 1:PROCESSING, 2:DONE, 3:DEAD
    retry_count INT NOT NULL DEFAULT 0,
    max_retries INT NOT NULL DEFAULT 5,
    locked_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_event_queue_poll
    ON sys_event_queue (topic, consumer_group, status, locked_until, id);
-- Idempotent migration for existing deployments created before sharding keys.
ALTER TABLE sys_event_queue ADD COLUMN IF NOT EXISTS sharding_key VARCHAR(128) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_event_queue_shard_pending
    ON sys_event_queue (topic, consumer_group, sharding_key, status, id)
    WHERE sharding_key <> '';
CREATE INDEX IF NOT EXISTS idx_event_queue_finished
    ON sys_event_queue (status, updated_at) WHERE status IN (2, 3);

-- 2. Redis cache & workflow checkpoint replacement: UNLOGGED table (no WAL)
CREATE UNLOGGED TABLE IF NOT EXISTS sys_kv_cache (
    k VARCHAR(512) PRIMARY KEY,
    v BYTEA NOT NULL,
    expires_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_kv_cache_expires
    ON sys_kv_cache (expires_at) WHERE expires_at IS NOT NULL;

-- 3. Redis ID generator replacement: segment allocation table (Leaf mode)
CREATE TABLE IF NOT EXISTS sys_id_segment (
    biz_tag VARCHAR(64) PRIMARY KEY,
    max_id BIGINT NOT NULL DEFAULT 100000,
    step INT NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO sys_id_segment (biz_tag, max_id, step)
VALUES ('global', 1000000, 1000)
ON CONFLICT DO NOTHING;

-- 4. Milvus + ES knowledge index replacement: vector + full-text hybrid retrieval
CREATE TABLE IF NOT EXISTS sys_knowledge_chunks (
    id BIGINT PRIMARY KEY,
    collection_name VARCHAR(128) NOT NULL,
    knowledge_id BIGINT NOT NULL,
    document_id BIGINT NOT NULL,
    content TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    embedding vector(1536), -- adjust to the actual embedding model dimension
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_kc_collection
    ON sys_knowledge_chunks (collection_name, knowledge_id, document_id);
CREATE INDEX IF NOT EXISTS idx_kc_content_trgm
    ON sys_knowledge_chunks USING GIN (content gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_kc_embedding_hnsw
    ON sys_knowledge_chunks USING hnsw (embedding vector_cosine_ops);

-- 5. Workspace / resource search replacement (SEARCH_TYPE=postgres)
-- Holds documents currently indexed into Elasticsearch by the legacy search domain,
-- enabling direct SQL queries with pg_trgm GIN indexes instead of an ES cluster.
CREATE TABLE IF NOT EXISTS project_draft (
    id BIGINT PRIMARY KEY,
    type INT NOT NULL DEFAULT 0,
    status INT NOT NULL DEFAULT 0,
    name TEXT NOT NULL DEFAULT '',
    space_id BIGINT NOT NULL DEFAULT 0,
    owner_id BIGINT NOT NULL DEFAULT 0,
    has_published INT NOT NULL DEFAULT 0,
    is_fav INT NOT NULL DEFAULT 0,
    is_recently_open INT NOT NULL DEFAULT 0,
    create_time_ms BIGINT NOT NULL DEFAULT 0,
    update_time_ms BIGINT NOT NULL DEFAULT 0,
    publish_time_ms BIGINT NOT NULL DEFAULT 0,
    fav_time_ms BIGINT NOT NULL DEFAULT 0,
    recently_open_ms BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_project_draft_name_trgm
    ON project_draft USING GIN (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_project_draft_space_update
    ON project_draft (space_id, update_time_ms DESC);
CREATE INDEX IF NOT EXISTS idx_project_draft_owner ON project_draft (owner_id);

CREATE TABLE IF NOT EXISTS newcoze_resource (
    res_id BIGINT PRIMARY KEY,
    res_type INT NOT NULL DEFAULT 0,
    res_sub_type INT,
    name TEXT NOT NULL DEFAULT '',
    owner_id BIGINT NOT NULL DEFAULT 0,
    space_id BIGINT NOT NULL DEFAULT 0,
    app_id BIGINT NOT NULL DEFAULT 0,
    biz_status BIGINT,
    publish_status INT,
    create_time_ms BIGINT NOT NULL DEFAULT 0,
    update_time_ms BIGINT NOT NULL DEFAULT 0,
    publish_time_ms BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_newcoze_resource_name_trgm
    ON newcoze_resource USING GIN (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_newcoze_resource_space
    ON newcoze_resource (space_id, app_id, res_type, update_time_ms DESC);
CREATE INDEX IF NOT EXISTS idx_newcoze_resource_owner ON newcoze_resource (owner_id);
