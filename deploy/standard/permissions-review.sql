-- Run against an offline PostgreSQL copy after migration 000129.
-- No message bodies, credentials or file contents are returned.
SELECT k.tenant_id,k.id,k.creator_id,m.id AS membership_id,m.role,m.status,
       count(DISTINCT s.organization_id) AS shared_orgs
FROM knowledge_bases k
LEFT JOIN tenant_members m ON m.tenant_id=k.tenant_id AND m.user_id=k.creator_id AND m.deleted_at IS NULL
LEFT JOIN kb_shares s ON s.knowledge_base_id=k.id AND s.deleted_at IS NULL
LEFT JOIN kb_permission_rules d ON d.kb_id=k.id AND d.member_id=0
WHERE k.deleted_at IS NULL AND NOT k.is_temporary AND d.kb_id IS NULL
GROUP BY k.tenant_id,k.id,k.creator_id,m.id,m.role,m.status ORDER BY 1,2;
SELECT tenant_id,id,user_id,role,status FROM tenant_members WHERE deleted_at IS NULL ORDER BY 1,2;
SELECT tenant_id,id,config->>'kb_selection_mode' AS kb_mode,config->'knowledge_bases' AS kb_ids
FROM custom_agents WHERE deleted_at IS NULL ORDER BY 1,2;
SELECT s.tenant_id,count(*) AS unverifiable_answers FROM messages m
JOIN sessions s ON s.id=m.session_id WHERE m.role='assistant' AND m.deleted_at IS NULL
AND m.execution_context->'answer_kb_ids' IS NULL GROUP BY 1;
SELECT tenant_id,count(*) AS memory_rows FROM memory_items GROUP BY 1;
