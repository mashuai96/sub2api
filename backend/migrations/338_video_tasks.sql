-- 异步视频任务表。
--
-- 设计要点：
--  1. account_id 在提交时固化，轮询不再经过调度器——任务生命周期不依赖
--     Redis 会话缓存，缓存过期或 Redis 重启都不会丢任务。
--  2. billing_* 四个字段是提交时的计费快照。xAI 的状态接口不返回分辨率，
--     所以分辨率只能来自请求，必须随任务持久化，否则完成时只能按 480p 兜底。
--  3. billing_claimed_at 是结算的原子领取标记，防止客户端并发轮询重复扣费。
--  4. 本表只存任务状态，不存账务；结算写 usage_logs，账务仍单一来源。
CREATE TABLE IF NOT EXISTS video_tasks (
    id                     BIGSERIAL PRIMARY KEY,
    task_id                VARCHAR(64)   NOT NULL,
    user_id                BIGINT        NOT NULL,
    api_key_id             BIGINT        NOT NULL,
    group_id               BIGINT,
    account_id             BIGINT        NOT NULL,
    protocol               VARCHAR(32)   NOT NULL,
    model                  VARCHAR(128)  NOT NULL,
    upstream_model         VARCHAR(128)  NOT NULL DEFAULT '',
    provider_task_id       VARCHAR(255)  NOT NULL DEFAULT '',
    status                 VARCHAR(32)   NOT NULL DEFAULT 'queued',
    progress               INT           NOT NULL DEFAULT 0,
    request_payload        JSONB         NOT NULL DEFAULT '{}'::jsonb,

    -- 计费快照
    pricing_mode           VARCHAR(16)   NOT NULL DEFAULT 'per_second',
    estimated_resolution   VARCHAR(16),
    estimated_duration_sec INT,
    billing_claimed_at     TIMESTAMPTZ,

    -- 结果（url 已转存到对象存储，不含上游地址）
    result                 JSONB,
    error                  JSONB,
    http_status            INT           NOT NULL DEFAULT 0,
    duration_seconds       INT,
    resolution             VARCHAR(16),
    moderated              BOOLEAN       NOT NULL DEFAULT FALSE,
    storage_key            VARCHAR(512),
    stored_at              TIMESTAMPTZ,
    -- 对象存储清理标记：清理任务删除对象后置位，账务行（usage_logs）不受影响。
    storage_deleted_at     TIMESTAMPTZ,
    -- 转存失败时保留的上游地址：只重试转存用，不返回给客户端。
    -- 生命周期与 expires_at 一致，过期即随任务行失效。
    upstream_video_url     VARCHAR(1024),

    -- 账务过程量（不是账务源）
    hold_amount            NUMERIC(20,10),
    actual_cost            NUMERIC(20,10),
    currency               VARCHAR(16)   NOT NULL DEFAULT 'USD',
    hold_id                VARCHAR(128),

    idempotency_key        VARCHAR(255),
    attempts               INT           NOT NULL DEFAULT 0,

    created_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    submitted_at           TIMESTAMPTZ,
    completed_at           TIMESTAMPTZ,
    expires_at             TIMESTAMPTZ   NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_video_tasks_task_id
    ON video_tasks (task_id);

-- 幂等：同一 API Key 下同一个 Idempotency-Key 只允许一条
CREATE UNIQUE INDEX IF NOT EXISTS idx_video_tasks_idempotency
    ON video_tasks (api_key_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

-- 过期清扫按 expires_at 扫非终态任务
CREATE INDEX IF NOT EXISTS idx_video_tasks_expiry
    ON video_tasks (expires_at)
    WHERE status IN ('queued', 'processing');

CREATE INDEX IF NOT EXISTS idx_video_tasks_user
    ON video_tasks (user_id, created_at DESC);

-- 在途任务配额统计：按用户数非终态任务
CREATE INDEX IF NOT EXISTS idx_video_tasks_user_inflight
    ON video_tasks (user_id)
    WHERE status IN ('queued', 'processing');

CREATE INDEX IF NOT EXISTS idx_video_tasks_account
    ON video_tasks (account_id, created_at DESC);

-- 分组视频计费配置。
-- Native video_price_* and video_model_prices remain USD/second.
-- Async per-request prices use video_per_request_price_* or ordered rules.
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS video_pricing_mode VARCHAR(16) NOT NULL DEFAULT 'per_second',
    ADD COLUMN IF NOT EXISTS video_per_request_price_480p  NUMERIC(20,10),
    ADD COLUMN IF NOT EXISTS video_per_request_price_720p  NUMERIC(20,10),
    ADD COLUMN IF NOT EXISTS video_per_request_price_1080p NUMERIC(20,10),
    ADD COLUMN IF NOT EXISTS video_max_inflight_per_user   INT NOT NULL DEFAULT 5;

COMMENT ON COLUMN groups.video_pricing_mode IS '视频计费模式：per_second（按秒）/ per_request（按次）';
COMMENT ON COLUMN groups.video_max_inflight_per_user IS '每用户在途视频任务上限，0 表示不限制';
