-- Names belong to each account. A shared network can have different aliases.
CREATE TABLE account_networks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    network_id text NOT NULL REFERENCES networks ON DELETE CASCADE,
    account_id bigint NOT NULL REFERENCES mem_accounts ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('owner', 'member')),
    name text NOT NULL CHECK (name ~ '^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$'),
    UNIQUE (account_id, name),
    UNIQUE (account_id, network_id)
);
CREATE UNIQUE INDEX account_networks_owner ON account_networks (network_id) WHERE role = 'owner';
CREATE INDEX account_networks_network ON account_networks (network_id);
INSERT INTO account_networks (network_id, account_id, role, name)
    SELECT default_network, id, 'owner', 'main' FROM mem_accounts;

-- An account's default network must be an active membership. Reassign it in the same
-- transaction before removing a membership that is still the default.
ALTER TABLE mem_accounts
    DROP CONSTRAINT mem_accounts_default_network_fkey,
    DROP CONSTRAINT mem_accounts_default_network_key,
    ADD FOREIGN KEY (id, default_network) REFERENCES account_networks(account_id, network_id)
    DEFERRABLE INITIALLY DEFERRED;

-- Removing a member revokes their grants, even if they later rejoin.
CREATE TABLE agent_grants (
    digest bytea PRIMARY KEY,
    membership_id bigint NOT NULL REFERENCES account_networks ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX agent_grants_member ON agent_grants (membership_id);
CREATE INDEX agent_grants_expiry ON agent_grants (expires_at);
