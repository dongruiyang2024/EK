package router

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/handler"
	"github.com/Tencent/WeKnora/internal/middleware"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type policyDocuments struct {
	access.DocumentPolicies
	interfaces.KnowledgeService
	stored          *types.Knowledge
	rights          access.KBRight
	opened, updated int
	outage          bool
}

func (d *policyDocuments) DocumentRights(context.Context, []string) (map[string]access.KBRight, error) {
	if d.outage {
		return nil, context.DeadlineExceeded
	}
	return map[string]access.KBRight{"kb": d.rights, "other": 0}, nil
}
func (d *policyDocuments) GetKnowledgeByIDOnly(context.Context, string) (*types.Knowledge, error) {
	return d.stored, nil
}
func (d *policyDocuments) GetKnowledgeByID(context.Context, string) (*types.Knowledge, error) {
	return d.stored, nil
}
func (d *policyDocuments) GetKnowledgeBatch(context.Context, uint64, []string) ([]*types.Knowledge, error) {
	return []*types.Knowledge{d.stored, {ID: "hidden", KnowledgeBaseID: "other", TenantID: 1, FilePath: "other.pdf"}}, nil
}
func (d *policyDocuments) GetKnowledgeFile(context.Context, string) (io.ReadCloser, string, error) {
	d.opened++
	return io.NopCloser(strings.NewReader("original")), "file.pdf", nil
}
func (d *policyDocuments) UpdateKnowledge(ctx context.Context, k *types.Knowledge) error {
	if !access.HasKBGrant(ctx, "kb", 1, types.OrgRoleEditor) {
		return access.ErrForbidden
	}
	d.updated++
	return nil
}

type policyKBs struct {
	interfaces.KnowledgeBaseService
	kb *types.KnowledgeBase
}

func (s *policyKBs) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return s.kb, nil
}
func (s *policyKBs) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return []*types.KnowledgeBase{s.kb, {ID: "other", Name: "unlisted", TenantID: 1}}, nil
}
func (s *policyKBs) FillKnowledgeBaseCounts(context.Context, *types.KnowledgeBase) error { return nil }

func TestKBPolicyDocumentHTTP(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	enabled := true
	cfg := &config.Config{Tenant: &config.TenantConfig{EnableRBAC: &enabled}}
	docs := &policyDocuments{stored: &types.Knowledge{ID: "doc", TenantID: 1, KnowledgeBaseID: "kb", Title: "visible", FilePath: "private.pdf", FileHash: "hash-secret"}}
	kbs := &policyKBs{kb: &types.KnowledgeBase{ID: "kb", Name: "library", CreatorID: "another", TenantID: 1, Description: "sensitive"}}
	g := &rbacGuards{cfg: cfg, knowledgeService: docs, kbService: kbs}
	r := gin.New()
	r.Use(middleware.ErrorHandler(), func(c *gin.Context) {
		caller := types.Caller{UserID: "member", TenantID: 1, Role: types.TenantRoleContributor}
		ctx := types.WithExecutionTenant(types.WithCaller(c.Request.Context(), caller), 1)
		ctx = context.WithValue(ctx, types.TenantRoleContextKey, caller.Role)
		c.Request = c.Request.WithContext(access.WithDocumentPolicies(ctx, docs))
		c.Set(types.TenantIDContextKey.String(), caller.TenantID)
		c.Set(types.UserIDContextKey.String(), caller.UserID)
		c.Next()
	})
	group := r.Group("/api/v1")
	RegisterKnowledgeRoutes(group, handler.NewKnowledgeHandler(cfg, docs, kbs, nil, nil, nil, nil, nil, nil, nil, nil), g)
	RegisterKnowledgeBaseRoutes(group, handler.NewKnowledgeBaseHandler(cfg, kbs, docs, nil, nil, nil, nil, nil, nil, nil, nil, nil), g)
	call := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, "%s %s: %s", method, path, w.Body.String())
		return w.Body.String()
	}
	const batch = "/knowledge-bases/kb/knowledge/batch-download"
	const selection = `{"ids":["doc"]}`
	const edit = `{"title":"changed"}`
	docs.rights = access.Ask
	call("GET", "/knowledge/doc", "", 403)
	require.NotContains(t, call("GET", "/knowledge-bases", "", 200), "library")
	const picker = "/knowledge-bases?include_qa=true"
	require.JSONEq(t, `{"success":true,"data":[],"qa":[{"id":"kb","name":"library"}]}`, call("GET", picker, "", 200))
	docs.rights = access.Read
	require.Contains(t, call("GET", picker, "", 200), `"qa":[]`)
	docs.rights = access.Ask | access.Read
	require.Contains(t, call("GET", picker, "", 200), `"qa":[{"id":"kb","name":"library"}]`)
	docs.rights = access.Manage
	for _, path := range []string{"/knowledge-bases", "/knowledge-bases/kb"} {
		row := call("GET", path, "", 200)
		require.Contains(t, row, `"document_rights":16`)
		require.NotContains(t, row, "sensitive")
		require.NotContains(t, row, "knowledge_count")
		require.NotContains(t, row, "unlisted")
	}
	call("GET", "/knowledge/doc", "", 403)
	docs.rights = access.Read
	details := call("GET", "/knowledge/doc", "", 200)
	require.Contains(t, details, "visible")
	require.NotContains(t, details, "private.pdf")
	require.NotContains(t, details, "hash-secret")
	require.Equal(t, "private.pdf", docs.stored.FilePath)
	for _, path := range []string{"/knowledge/doc/preview", "/knowledge/doc/download"} {
		call("GET", path, "", 403)
	}
	call("POST", batch, selection, 403)
	docs.rights = access.Read | access.Download
	call("PUT", "/knowledge/doc", edit, 403)
	call("POST", batch, `{"ids":["doc","hidden"]}`, 404)
	require.Zero(t, docs.opened)
	require.Zero(t, docs.updated)
	require.Equal(t, "original", call("GET", "/knowledge/doc/download", "", 200))
	require.Equal(t, "original", call("GET", "/knowledge/doc/preview", "", 200))
	require.True(t, strings.HasPrefix(call("POST", batch, selection, 200), "PK"))
	docs.rights = access.Read | access.Edit
	require.NotContains(t, call("PUT", "/knowledge/doc", edit, 200), "private.pdf")
	require.Equal(t, 1, docs.updated)
	call("GET", "/knowledge/doc/preview", "", 403)
	docs.rights = 0
	call("GET", "/knowledge/doc", "", 403)
	docs.outage = true
	call("GET", "/knowledge/doc/download", "", 503)
	call("GET", "/knowledge-bases", "", 503)
	require.Equal(t, 3, docs.opened)
}
