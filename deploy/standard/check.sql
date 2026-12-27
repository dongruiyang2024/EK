-- Read-only release gate for standard deployments, after migration.
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM schema_migrations WHERE version=129 AND NOT dirty) THEN
    RAISE EXCEPTION '需要迁移到 129，且迁移状态必须正常';
  END IF;
  IF NOT EXISTS (SELECT FROM users WHERE is_system_admin AND is_active AND deleted_at IS NULL) THEN
    RAISE EXCEPTION '缺少有效系统管理员';
  END IF;
  IF EXISTS (
    SELECT FROM knowledge_bases k
    WHERE k.deleted_at IS NULL AND NOT k.is_temporary AND (
      NOT EXISTS (SELECT FROM kb_permission_rules d WHERE d.kb_id=k.id AND d.tenant_id=k.tenant_id AND d.member_id=0)
      OR NOT EXISTS (
        SELECT FROM kb_permission_rules p
        JOIN tenant_members m ON m.id=p.member_id AND m.tenant_id=k.tenant_id
        JOIN users u ON u.id=m.user_id AND u.is_active AND u.deleted_at IS NULL
        WHERE p.tenant_id=k.tenant_id AND p.kb_id=k.id AND (p.rights & 16)=16
          AND m.status='active' AND m.deleted_at IS NULL
          AND (m.role IN ('owner','admin') OR (m.role='contributor' AND m.user_id=k.creator_id))
      )
    )
  ) THEN RAISE EXCEPTION '知识库授权或管理人未核准'; END IF;
END $$;
SELECT tenant_id,id,embedding_model_id,summary_model_id
FROM knowledge_bases WHERE deleted_at IS NULL AND NOT is_temporary ORDER BY tenant_id,id;
SELECT tenant_id,parse_status,count(*) FROM knowledges
 WHERE deleted_at IS NULL GROUP BY 1,2 ORDER BY 1,2;
