-- member_id = 0 stores the default and the version for the whole KB.
-- Individual rules refer to the membership, so a new invitation starts fresh.
CREATE TABLE IF NOT EXISTS kb_permission_rules (
    tenant_id BIGINT NOT NULL,
    kb_id VARCHAR(36) NOT NULL,
    member_id BIGINT NOT NULL,
    rights SMALLINT NOT NULL CHECK (rights BETWEEN 0 AND 31),
    revision BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, kb_id, member_id),
    CHECK (member_id <> 0 OR rights < 16)
);
