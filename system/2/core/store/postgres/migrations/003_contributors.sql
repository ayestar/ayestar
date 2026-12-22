-- Attribution belongs to the account and survives leaving a network.
ALTER TABLE episodes ADD COLUMN contributor_id bigint REFERENCES mem_accounts ON DELETE SET NULL;

CREATE TABLE conversation_contributors (
    network_id text NOT NULL REFERENCES networks ON DELETE CASCADE,
    conversation_id text NOT NULL,
    contributor_id bigint REFERENCES mem_accounts ON DELETE SET NULL,
    PRIMARY KEY (network_id, conversation_id)
);

-- Before sharing, only the owner could write. Leave ambiguous archives unattributed.
UPDATE episodes e SET contributor_id = n.account_id
FROM account_networks n
WHERE n.network_id = e.network_id AND n.role = 'owner'
  AND NOT EXISTS (SELECT FROM account_networks m WHERE m.network_id = n.network_id AND m.role = 'member');

INSERT INTO conversation_contributors (network_id, conversation_id, contributor_id)
SELECT DISTINCT c.network_id, c.conversation_id, n.account_id
FROM conversation_items c
LEFT JOIN account_networks n ON n.network_id = c.network_id AND n.role = 'owner'
  AND NOT EXISTS (SELECT FROM account_networks m WHERE m.network_id = c.network_id AND m.role = 'member');
