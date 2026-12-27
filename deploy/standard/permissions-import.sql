-- Use only on a stopped copy. The operator supplies the reviewed TEMP table
-- ek_review(tenant_id BIGINT,kb_id VARCHAR(36) PRIMARY KEY,manager_id BIGINT).
-- Both rows are one statement. Existing policies and unresolved owners are
-- left untouched. A manager gets only Manage, never implicit document access.
WITH eligible AS (
 SELECT k.tenant_id,k.id AS kb_id,m.id AS manager_id
 FROM ek_review r
 JOIN knowledge_bases k ON k.id=r.kb_id AND k.tenant_id=r.tenant_id
 JOIN tenant_members m ON m.id=r.manager_id AND m.tenant_id=k.tenant_id
 JOIN users u ON u.id=m.user_id AND u.is_active AND u.deleted_at IS NULL
 WHERE k.deleted_at IS NULL AND NOT k.is_temporary AND m.status='active' AND m.deleted_at IS NULL
 AND (m.role IN ('owner','admin') OR (m.role='contributor' AND m.user_id=k.creator_id))
 AND NOT EXISTS (SELECT 1 FROM kb_permission_rules d WHERE d.kb_id=k.id)
)
INSERT INTO kb_permission_rules(tenant_id,kb_id,member_id,rights)
 SELECT tenant_id,kb_id,0,0 FROM eligible
 UNION ALL SELECT tenant_id,kb_id,manager_id,16 FROM eligible;
