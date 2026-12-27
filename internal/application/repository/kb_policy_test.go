package repository

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func policyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	var driver gorm.Dialector = sqlite.Open(filepath.Join(t.TempDir(), "acl.db"))
	file := "../../../migrations/sqlite/000046_kb_permission_rules.up.sql"
	if dsn := os.Getenv("EK_POLICY_TEST_POSTGRES"); dsn != "" {
		// Use a unique schema so the optional PostgreSQL test never writes to existing tables.
		schema := fmt.Sprintf("ek_test_%d", time.Now().UnixNano())
		root, err := gorm.Open(postgres.Open(dsn))
		require.NoError(t, err)
		require.NoError(t, root.Exec("CREATE SCHEMA "+schema).Error)
		t.Cleanup(func() {
			require.NoError(t, root.Exec("DROP SCHEMA "+schema+" CASCADE").Error)
			con, _ := root.DB()
			con.Close()
		})
		driver = postgres.Open(dsn + " search_path=" + schema)
		file = "../../../migrations/versioned/000129_kb_permission_rules.up.sql"
	}
	db, err := gorm.Open(driver)
	require.NoError(t, err)
	con, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { con.Close() })
	if db.Dialector.Name() == "sqlite" {
		con.SetMaxOpenConns(1)
	}
	require.NoError(t, db.AutoMigrate(&types.KnowledgeBase{}, &types.TenantMember{}, &types.AuditLog{}))
	migration, err := os.ReadFile(file)
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(migration)).Error)
	for _, sql := range []string{
		"CREATE TABLE tenants (id BIGINT PRIMARY KEY,deleted_at TIMESTAMP)",
		"INSERT INTO tenants(id) VALUES(1),(2)",
		"CREATE TABLE users (id VARCHAR(36) PRIMARY KEY,username TEXT,is_active BOOLEAN,deleted_at TIMESTAMP)",
		"INSERT INTO users VALUES ('a','林',true,NULL),('b','周',true,NULL),('c','陈',true,NULL),('d','赵',true,NULL),('x','外部',true,NULL),('z','停用',false,NULL)",
		"ALTER TABLE users ADD COLUMN is_system_admin BOOLEAN DEFAULT FALSE",
		"ALTER TABLE users ADD COLUMN updated_at TIMESTAMP",
		"CREATE TABLE auth_tokens (user_id TEXT, is_revoked BOOLEAN, updated_at TIMESTAMP, deleted_at TIMESTAMP)",
		"INSERT INTO tenant_members(id,tenant_id,user_id,role,status) VALUES (1,1,'a','contributor','active'),(2,1,'b','admin','active'),(3,1,'c','viewer','active'),(4,1,'d','contributor','active'),(5,2,'x','owner','active'),(6,1,'z','owner','active')",
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	require.NoError(t, NewKnowledgeBaseRepository(db).CreateKnowledgeBase(policyActor("a"), &types.KnowledgeBase{ID: "kb", Name: "服务", TenantID: 1, CreatorID: "a"}))
	return db
}
func policyActor(id string) context.Context {
	return types.WithCaller(context.Background(), types.Caller{TenantID: 1, UserID: id, Role: types.TenantRoleOwner})
}
func policyChange(rev uint64, id, mode string, rights access.KBRight) KBPolicyUpdate {
	return KBPolicyUpdate{rev, id, mode, &rights}
}

func TestKBPolicyManagement(t *testing.T) {
	db := policyTestDB(t)
	store := NewKBPolicyRepository(db)
	a := policyActor("a")
	p, err := store.Get(a, "kb")
	require.NoError(t, err)
	require.Len(t, p.Members, 4)
	require.Equal(t, access.AllRights, p.Members[0].Effective)
	require.Zero(t, p.Members[1].Effective)
	for _, ctx := range []context.Context{policyActor("b"), policyActor("z"), types.WithCaller(a, types.Caller{TenantID: 2, UserID: "x"}), types.WithTenantAPIKeyScope(a, types.TenantAPIKeyScope{KeyID: 1})} {
		_, err = store.Get(ctx, "kb")
		require.ErrorIs(t, err, access.ErrForbidden)
		require.ErrorIs(t, store.Update(ctx, "kb", policyChange(1, "default", "default", access.Ask)), access.ErrForbidden)
	}
	for _, id := range []string{"1", "5", "6", "0", ""} {
		require.ErrorIs(t, store.Update(a, "kb", policyChange(1, id, "deny", 0)), access.ErrForbidden)
	}
	for _, c := range []KBPolicyUpdate{policyChange(1, "3", "fixed", access.Download|access.Read), policyChange(1, "4", "fixed", access.Manage), policyChange(1, "default", "default", access.Manage), policyChange(1, "2", "fixed", access.Edit)} {
		require.ErrorIs(t, store.Update(a, "kb", c), access.ErrInvalidRule)
	}
	require.NoError(t, store.Update(a, "kb", policyChange(1, "default", "default", access.Ask|access.Read|access.Edit)))
	require.ErrorIs(t, store.Update(a, "kb", policyChange(1, "3", "deny", 0)), access.ErrStaleRule)
	p, err = store.Get(a, "kb")
	require.NoError(t, err)
	require.Equal(t, access.Ask|access.Read, p.Members[2].Effective)
	require.JSONEq(t, `{"actor":"林","member":"","before":{"mode":"default","rights":0},"after":{"mode":"default","rights":11},"affected":["2","3","4"]}`, string(p.History[0].Details))
	require.Equal(t, access.Ask|access.Read|access.Edit, p.Members[3].Effective)
	require.NoError(t, store.Update(a, "kb", policyChange(2, "3", "deny", 0)))
	require.NoError(t, store.Update(a, "kb", policyChange(3, "default", "default", access.Ask)))
	require.NoError(t, store.Update(a, "kb", policyChange(4, "2", "fixed", access.Manage)))
	p, err = store.Get(policyActor("b"), "kb")
	require.NoError(t, err)
	require.Zero(t, p.Members[2].Effective)
	require.Equal(t, access.Manage, p.Members[1].Effective)
	require.Len(t, p.History, 4)
	require.JSONEq(t, `{"actor":"林","member":"周","before":{"mode":"inherit","rights":0},"after":{"mode":"fixed","rights":16}}`, string(p.History[0].Details))
	require.NoError(t, store.Update(a, "kb", policyChange(5, "3", "inherit", 0)))
	p, err = store.Get(a, "kb")
	require.NoError(t, err)
	require.Equal(t, access.Ask, p.Members[2].Effective)
	require.NoError(t, db.Exec("DROP TABLE audit_logs").Error)
	require.Error(t, store.Update(a, "kb", policyChange(6, "2", "deny", 0)))
	rights, err := store.DocumentRights(policyActor("b"), []string{"kb"})
	require.NoError(t, err)
	require.Equal(t, access.Manage, rights["kb"])
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "false")
	_, err = store.Get(a, "kb")
	require.ErrorIs(t, err, access.ErrForbidden)
}

func TestKBPolicyManagerLifecycle(t *testing.T) {
	db := policyTestDB(t)
	m := NewTenantMemberRepository(db)
	store := NewKBPolicyRepository(db)
	a := policyActor("a")
	require.ErrorIs(t, m.SoftDelete(a, "a", 1), ErrLastKBManager)
	require.ErrorIs(t, m.UpdateRole(a, "a", 1, types.TenantRoleViewer), ErrLastKBManager)
	require.ErrorIs(t, NewUserRepository(db).DeleteUser(a, "a"), ErrLastKBManager)
	_, err := NewUserRepository(db).SetUserActive(a, "a", "b", false)
	require.ErrorIs(t, err, ErrLastKBManager)
	require.NoError(t, store.Update(a, "kb", policyChange(1, "2", "fixed", access.Manage)))
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []string{"a", "b"} {
		wg.Go(func() { errs[i] = m.SoftDelete(a, id, 1) })
	}
	wg.Wait()
	removed, remaining := "a", "b"
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
		removed, remaining = remaining, removed
	}
	require.NoError(t, errs[0])
	require.ErrorIs(t, errs[1], ErrLastKBManager)
	require.NoError(t, m.Create(a, &types.TenantMember{ID: 7, UserID: removed, TenantID: 1, Role: types.TenantRoleAdmin}))
	_, err = store.Get(policyActor(removed), "kb")
	require.ErrorIs(t, err, access.ErrForbidden)
	_, err = store.Get(policyActor(remaining), "kb")
	require.NoError(t, err)
}

func TestKBPolicyCreationAndInactiveMembership(t *testing.T) {
	db := policyTestDB(t)
	a := policyActor("a")
	repo := NewKnowledgeBaseRepository(db)
	accessRepo := NewKBPolicyRepository(db)
	for _, id := range []string{"c", "x", "z"} {
		err := repo.CreateKnowledgeBase(policyActor(id), &types.KnowledgeBase{ID: "bad", TenantID: 1, CreatorID: id})
		require.ErrorIs(t, err, access.ErrForbidden)
	}
	require.NoError(t, db.Exec("UPDATE tenant_members SET status='suspended' WHERE id=3").Error)
	require.ErrorIs(t, accessRepo.Update(a, "kb", policyChange(1, "3", "fixed", access.Ask)), access.ErrForbidden)
	require.NoError(t, db.Exec("DROP TABLE kb_permission_rules").Error)
	require.Error(t, repo.CreateKnowledgeBase(a, &types.KnowledgeBase{ID: "rollback", TenantID: 1, CreatorID: "a"}))
	var n int64
	require.NoError(t, db.Model(&types.KnowledgeBase{}).Where("id <> ?", "kb").Count(&n).Error)
	require.Zero(t, n)
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "false")
	require.NoError(t, repo.CreateKnowledgeBase(a, &types.KnowledgeBase{ID: "legacy", TenantID: 1, CreatorID: "a"}))
}

func TestKBPolicyDocumentRights(t *testing.T) {
	db := policyTestDB(t)
	store := NewKBPolicyRepository(db)
	a := policyActor("a")
	require.NoError(t, store.Update(a, "kb", policyChange(1, "default", "default", access.Read|access.Download|access.Edit)))
	require.NoError(t, store.Update(a, "kb", policyChange(2, "2", "fixed", access.Manage)))
	require.NoError(t, store.Update(a, "kb", policyChange(3, "4", "fixed", access.Read|access.Download)))
	check := func(ctx context.Context, want access.KBRight) {
		t.Helper()
		rights, err := store.DocumentRights(ctx, []string{"kb", "old", "kb"})
		require.NoError(t, err)
		require.Equal(t, map[string]access.KBRight{"kb": want}, rights)
	}
	check(a, access.AllRights)
	check(policyActor("b"), access.Manage)
	check(policyActor("c"), access.Read)
	check(policyActor("d"), access.Read|access.Download)
	check(policyActor("z"), 0)
	check(policyActor("x"), 0)
	check(types.WithCaller(context.Background(), types.Caller{TenantID: 2, UserID: "a"}), 0)
	check(types.WithTenantAPIKeyScope(a, types.TenantAPIKeyScope{FullAccess: true}), 0)
	require.NoError(t, store.Update(a, "kb", policyChange(4, "4", "deny", 0)))
	check(policyActor("d"), 0)
	require.NoError(t, db.Exec("UPDATE tenant_members SET status='removed' WHERE id=3").Error)
	check(policyActor("c"), 0)
	require.NoError(t, db.Exec("DROP TABLE kb_permission_rules").Error)
	_, err := access.CheckDocumentRight(access.WithDocumentPolicies(a, store), "kb", access.Read)
	require.ErrorIs(t, err, access.ErrPolicyUnavailable)
}

func TestKBPolicyCloneWorkerCreatesOnlyReservedKB(t *testing.T) {
	db := policyTestDB(t)
	source := &types.KnowledgeBase{ID: "kb", TenantID: 1}
	target := &types.KnowledgeBase{ID: "new", Name: "副本", TenantID: 1, CreatorID: "d"}
	ctx, err := access.WithKBTransferTask(context.Background(), source, target, 1, access.KBTransferClone, "task", true)
	require.NoError(t, err)
	repo := NewKnowledgeBaseRepository(db)
	require.ErrorIs(t, repo.CreateKnowledgeBase(ctx, &types.KnowledgeBase{ID: "other", TenantID: 1, CreatorID: "d"}), access.ErrForbidden)
	require.ErrorIs(t, repo.CreateKnowledgeBase(ctx, &types.KnowledgeBase{ID: "new", TenantID: 1, CreatorID: "a"}), access.ErrForbidden)
	require.NoError(t, repo.CreateKnowledgeBase(ctx, target))
	rights, err := NewKBPolicyRepository(db).DocumentRights(policyActor("d"), []string{"new"})
	require.NoError(t, err)
	require.Equal(t, access.AllRights, rights["new"])
	require.Empty(t, types.CallerFromContext(ctx).UserID)
}

func TestKBPolicyTransferAudience(t *testing.T) {
	db := policyTestDB(t)
	store := NewKBPolicyRepository(db)
	ctx := policyActor("a")
	require.NoError(t, NewKnowledgeBaseRepository(db).CreateKnowledgeBase(ctx, &types.KnowledgeBase{ID: "target", Name: "目标", TenantID: 1, CreatorID: "a"}))
	check := func(want bool) {
		t.Helper()
		targets, err := store.TransferTargets(ctx, "kb", []string{"target", "legacy"})
		require.NoError(t, err)
		require.Equal(t, want, targets["target"])
		require.False(t, targets["legacy"])
	}
	check(true)
	require.NoError(t, store.Update(ctx, "target", policyChange(1, "default", "default", access.Read)))
	check(false)
	require.NoError(t, store.Update(ctx, "kb", policyChange(1, "default", "default", access.Read)))
	check(true)
	require.NoError(t, store.Update(ctx, "kb", policyChange(2, "3", "deny", 0)))
	check(false)
	require.NoError(t, store.Update(ctx, "target", policyChange(2, "3", "deny", 0)))
	check(true)
	require.NoError(t, store.Update(ctx, "target", policyChange(3, "4", "fixed", access.Read|access.Download)))
	check(false)
}

func TestKBPolicyReviewedLegacyImport(t *testing.T) {
	db := policyTestDB(t)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "old", TenantID: 1, CreatorID: "a", Name: "old"}).Error)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "unknown", TenantID: 1, Name: "unknown"}).Error)
	require.NoError(t, db.Exec("CREATE TEMP TABLE ek_review(tenant_id BIGINT,kb_id VARCHAR(36) PRIMARY KEY,manager_id BIGINT)").Error)
	require.NoError(t, db.Exec("INSERT INTO ek_review VALUES(1,'kb',2),(1,'old',1),(1,'unknown',5)").Error)
	script, err := os.ReadFile("../../../deploy/standard/permissions-import.sql")
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		require.NoError(t, db.Exec(string(script)).Error)
	}
	store := NewKBPolicyRepository(db)
	rights, err := store.DocumentRights(policyActor("a"), []string{"old", "unknown", "kb"})
	require.NoError(t, err)
	require.Equal(t, access.Manage, rights["old"])
	require.NotContains(t, rights, "unknown")
	t.Setenv("EK_STANDARD", "true")
	strict, err := store.DocumentRights(policyActor("a"), []string{"old", "unknown", "missing"})
	require.NoError(t, err)
	require.Equal(t, access.Manage, strict["old"])
	for _, id := range []string{"unknown", "missing"} {
		require.Contains(t, strict, id)
		require.Zero(t, strict[id])
	}
	require.Equal(t, access.AllRights, rights["kb"])
	other, err := store.DocumentRights(policyActor("b"), []string{"old"})
	require.NoError(t, err)
	require.Zero(t, other["old"])
}
