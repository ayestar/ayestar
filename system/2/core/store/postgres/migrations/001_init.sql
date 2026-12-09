CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE networks (
    id         text PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE episodes (
    network_id        text NOT NULL REFERENCES networks ON DELETE CASCADE,
    id              text NOT NULL,
    seq             bigint GENERATED ALWAYS AS IDENTITY,
    content         text NOT NULL CHECK (btrim(content) <> ''),
    recorded_at     timestamptz NOT NULL,
    conversation_id text,
    captured_after  text,
    PRIMARY KEY (network_id, id)
);
CREATE INDEX episodes_order ON episodes (network_id, seq);
CREATE INDEX episodes_conversation ON episodes (network_id, conversation_id) WHERE conversation_id IS NOT NULL;

CREATE TABLE pending_episodes (
    network_id         text NOT NULL,
    episode_id       text NOT NULL,
    recorded_at      timestamptz NOT NULL,
    claim_id         text,
    claim_owner      text,
    claim_expires_at timestamptz,
    PRIMARY KEY (network_id, episode_id),
    FOREIGN KEY (network_id, episode_id) REFERENCES episodes ON DELETE CASCADE,
    CHECK ((claim_id IS NULL) = (claim_expires_at IS NULL))
);
CREATE INDEX pending_episodes_age ON pending_episodes (network_id, recorded_at);

CREATE TABLE conversation_items (
    network_id        text NOT NULL REFERENCES networks ON DELETE CASCADE,
    conversation_id text NOT NULL,
    id              text NOT NULL,
    sequence        integer NOT NULL,
    recorded_at     text,
    turn_id         text,
    item            json NOT NULL,
    PRIMARY KEY (network_id, conversation_id, id),
    UNIQUE (network_id, conversation_id, sequence)
);

CREATE TABLE wikis (
    network_id   text NOT NULL REFERENCES networks ON DELETE CASCADE,
    id         text NOT NULL,
    content    text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (network_id, id)
);

CREATE TABLE embeddings (
    network_id  text NOT NULL REFERENCES networks ON DELETE CASCADE,
    model     text NOT NULL,
    key       text NOT NULL,
    embedding vector NOT NULL,
    PRIMARY KEY (network_id, model, key)
);

CREATE TABLE dreamer_events (
    network_id text NOT NULL REFERENCES networks ON DELETE CASCADE,
    at       timestamptz NOT NULL,
    run_id   text NOT NULL,
    status   text NOT NULL,
    event    jsonb NOT NULL,
    PRIMARY KEY (network_id, run_id, status)
);
CREATE INDEX dreamer_events_recent ON dreamer_events (network_id, at DESC);

-- One signed-in user owns exactly one network for now. subject is the user's
-- stable ID from the identity provider.
CREATE TABLE mem_accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject text NOT NULL UNIQUE,
    default_network text NOT NULL UNIQUE REFERENCES networks ON DELETE CASCADE
);
