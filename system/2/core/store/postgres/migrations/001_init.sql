CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE brains (
    id         text PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE episodes (
    brain_id        text NOT NULL REFERENCES brains ON DELETE CASCADE,
    id              text NOT NULL,
    seq             bigint GENERATED ALWAYS AS IDENTITY,
    content         text NOT NULL CHECK (btrim(content) <> ''),
    recorded_at     timestamptz NOT NULL,
    conversation_id text,
    captured_after  text,
    PRIMARY KEY (brain_id, id)
);
CREATE INDEX episodes_order ON episodes (brain_id, seq);
CREATE INDEX episodes_conversation ON episodes (brain_id, conversation_id) WHERE conversation_id IS NOT NULL;

CREATE TABLE pending_episodes (
    brain_id         text NOT NULL,
    episode_id       text NOT NULL,
    recorded_at      timestamptz NOT NULL,
    claim_id         text,
    claim_owner      text,
    claim_expires_at timestamptz,
    PRIMARY KEY (brain_id, episode_id),
    FOREIGN KEY (brain_id, episode_id) REFERENCES episodes ON DELETE CASCADE,
    CHECK ((claim_id IS NULL) = (claim_expires_at IS NULL))
);
CREATE INDEX pending_episodes_age ON pending_episodes (brain_id, recorded_at);

CREATE TABLE conversation_items (
    brain_id        text NOT NULL REFERENCES brains ON DELETE CASCADE,
    conversation_id text NOT NULL,
    id              text NOT NULL,
    sequence        integer NOT NULL,
    recorded_at     text,
    turn_id         text,
    item            json NOT NULL,
    PRIMARY KEY (brain_id, conversation_id, id),
    UNIQUE (brain_id, conversation_id, sequence)
);

CREATE TABLE wikis (
    brain_id   text NOT NULL REFERENCES brains ON DELETE CASCADE,
    id         text NOT NULL,
    content    text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (brain_id, id)
);

CREATE TABLE embeddings (
    brain_id  text NOT NULL REFERENCES brains ON DELETE CASCADE,
    model     text NOT NULL,
    key       text NOT NULL,
    embedding vector NOT NULL,
    PRIMARY KEY (brain_id, model, key)
);

CREATE TABLE dreamer_events (
    brain_id text NOT NULL REFERENCES brains ON DELETE CASCADE,
    at       timestamptz NOT NULL,
    run_id   text NOT NULL,
    status   text NOT NULL,
    event    jsonb NOT NULL,
    PRIMARY KEY (brain_id, run_id, status)
);
CREATE INDEX dreamer_events_recent ON dreamer_events (brain_id, at DESC);
