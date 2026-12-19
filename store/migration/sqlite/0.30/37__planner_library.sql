-- The exercise library and its planning conventions, synced from the knowledge base
-- (requirement planner-agent-connector §2.2, §2.3). One set per user; the exercise's
-- guide document is its identity, so workouts that link the guide keep working.
CREATE TABLE planner_exercise (
  creator_id    INTEGER NOT NULL,
  doc_uid       TEXT    NOT NULL,
  name          TEXT    NOT NULL,
  aliases       TEXT    NOT NULL DEFAULT '[]',
  category      TEXT    NOT NULL,
  group_name    TEXT    NOT NULL DEFAULT '',
  locations     TEXT    NOT NULL DEFAULT '[]',
  equipment     TEXT    NOT NULL DEFAULT '[]',
  status        TEXT    NOT NULL DEFAULT 'candidate',
  agent_summary TEXT    NOT NULL DEFAULT '',
  source_url    TEXT    NOT NULL DEFAULT '',
  content_hash  TEXT    NOT NULL DEFAULT '',
  sync_ts       BIGINT  NOT NULL DEFAULT (strftime('%s', 'now')),
  PRIMARY KEY (creator_id, doc_uid)
);

CREATE TABLE planner_convention (
  creator_id  INTEGER NOT NULL,
  domain      TEXT    NOT NULL,
  content     TEXT    NOT NULL,
  source_urls TEXT    NOT NULL DEFAULT '[]',
  sync_ts     BIGINT  NOT NULL DEFAULT (strftime('%s', 'now')),
  PRIMARY KEY (creator_id, domain)
);
