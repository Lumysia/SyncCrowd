CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    last_heartbeat_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT users_role_check CHECK (role IN ('requester', 'worker'))
);

CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY,
    requester_id TEXT NOT NULL REFERENCES users(id),
    claimed_by TEXT REFERENCES users(id),
    title TEXT NOT NULL,
    payload TEXT NOT NULL,
    result_text TEXT,
    status TEXT NOT NULL,
    claim_deadline TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    submitted_at TIMESTAMPTZ,
    reviewed_at TIMESTAMPTZ,
    CONSTRAINT tasks_status_check CHECK (status IN ('open', 'claimed', 'submitted', 'approved', 'rejected'))
);

CREATE INDEX IF NOT EXISTS tasks_status_deadline_idx ON tasks (status, claim_deadline);
CREATE INDEX IF NOT EXISTS tasks_requester_idx ON tasks (requester_id, created_at DESC);
CREATE INDEX IF NOT EXISTS tasks_worker_idx ON tasks (claimed_by, created_at DESC);

