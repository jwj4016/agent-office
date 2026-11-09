-- What the app actually sent to an AI, one row per provider call: the
-- instructions and prompt as built, so a person can check the question
-- that was asked and what it cost. project_id is empty (NULL) for calls
-- made for the company rather than one service.
CREATE TABLE ai_calls (
    sequence        INTEGER PRIMARY KEY AUTOINCREMENT,
    id              TEXT NOT NULL UNIQUE,
    project_id      TEXT REFERENCES projects (id),
    kind            TEXT NOT NULL,
    title           TEXT NOT NULL DEFAULT '',
    run_id          TEXT NOT NULL DEFAULT '',
    step_attempt_id TEXT NOT NULL DEFAULT '',
    job_id          TEXT NOT NULL DEFAULT '',
    provider        TEXT NOT NULL,
    model           TEXT NOT NULL DEFAULT '',
    instructions    TEXT NOT NULL DEFAULT '',
    prompt          TEXT NOT NULL,
    context         TEXT NOT NULL DEFAULT '{}',
    status          TEXT NOT NULL DEFAULT 'working' CHECK (status IN ('working', 'succeeded', 'failed', 'cancelled', 'interrupted')),
    error           TEXT NOT NULL DEFAULT '',
    input_tokens    INTEGER NOT NULL DEFAULT 0,
    output_tokens   INTEGER NOT NULL DEFAULT 0,
    cost_usd        REAL,
    started_at      TEXT NOT NULL,
    ended_at        TEXT
);
CREATE INDEX ai_calls_project ON ai_calls (project_id, sequence);
