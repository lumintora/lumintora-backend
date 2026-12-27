-- Community features: user-published blogs + hackathon listings (college & corporate).
-- Shared/global content (not per-tenant). Idempotent — safe to re-run on every boot.

CREATE TABLE IF NOT EXISTS blog_posts (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    author_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug         VARCHAR(160) UNIQUE NOT NULL,
    title        VARCHAR(200) NOT NULL,
    excerpt      VARCHAR(400),
    content      TEXT NOT NULL,
    tags         TEXT[] NOT NULL DEFAULT '{}',
    cover_url    TEXT,
    status       VARCHAR(20) NOT NULL DEFAULT 'published',  -- draft | published
    views        INTEGER NOT NULL DEFAULT 0,
    published_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS blog_posts_published_idx ON blog_posts (status, published_at DESC);
CREATE INDEX IF NOT EXISTS blog_posts_author_idx    ON blog_posts (author_id, created_at DESC);

CREATE TABLE IF NOT EXISTS hackathons (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    host_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug         VARCHAR(160) UNIQUE NOT NULL,
    title        VARCHAR(200) NOT NULL,
    organization VARCHAR(200) NOT NULL,                      -- college / company name
    host_type    VARCHAR(20) NOT NULL DEFAULT 'college',     -- college | corporate
    tagline      VARCHAR(300),
    description  TEXT NOT NULL,
    theme        VARCHAR(200),
    mode         VARCHAR(20) DEFAULT 'online',               -- online | offline | hybrid
    location     VARCHAR(200),
    prize        VARCHAR(200),
    website      TEXT,
    apply_url    TEXT,
    starts_at    TIMESTAMPTZ,
    ends_at      TIMESTAMPTZ,
    register_by  TIMESTAMPTZ,
    status       VARCHAR(20) NOT NULL DEFAULT 'published',   -- draft | published
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS hackathons_published_idx ON hackathons (status, starts_at);
CREATE INDEX IF NOT EXISTS hackathons_host_idx      ON hackathons (host_id, created_at DESC);
