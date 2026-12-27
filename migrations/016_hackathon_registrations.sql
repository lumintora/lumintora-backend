-- Native hackathon registrations: a signed-in user registers to take part in a
-- hackathon listed on Lumintora. Global (not per-tenant). Idempotent.

CREATE TABLE IF NOT EXISTS hackathon_registrations (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    hackathon_id  UUID NOT NULL REFERENCES hackathons(id) ON DELETE CASCADE,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    team_name     VARCHAR(160),
    note          VARCHAR(500),
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (hackathon_id, user_id)
);
CREATE INDEX IF NOT EXISTS hackathon_reg_hack_idx ON hackathon_registrations (hackathon_id, created_at DESC);
CREATE INDEX IF NOT EXISTS hackathon_reg_user_idx ON hackathon_registrations (user_id, created_at DESC);
