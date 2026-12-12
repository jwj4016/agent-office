-- A connection that hit its provider's usage limit waits until the limit
-- resets; nothing new starts on it meanwhile.
CREATE TABLE provider_holds (
    connection_id TEXT PRIMARY KEY,
    reason        TEXT NOT NULL,
    until         TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

-- A request left to run to the end without a person ('끝까지 맡기기').
ALTER TABLE requests ADD COLUMN autopilot TEXT NOT NULL DEFAULT '{}';

-- A separate AI's check of a finished run against the work's done criteria.
CREATE TABLE autopilot_checks (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects (id),
    work_item_id  TEXT NOT NULL,
    run_id        TEXT NOT NULL UNIQUE,
    assignment_id TEXT NOT NULL,
    connection_id TEXT NOT NULL,
    model         TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'working', 'passed', 'failed', 'error')),
    reason        TEXT NOT NULL DEFAULT '',
    fixes         TEXT NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE INDEX autopilot_checks_open ON autopilot_checks (status, created_at);
CREATE INDEX autopilot_checks_work ON autopilot_checks (work_item_id);
