package access

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestKBPolicyRights(t *testing.T) {
	for _, tc := range []struct {
		role    types.TenantRole
		creator bool
		want    KBRight
	}{
		{types.TenantRoleViewer, true, Ask | Read},
		{types.TenantRoleContributor, false, Ask | Read | Download | Edit},
		{types.TenantRoleContributor, true, AllRights},
		{types.TenantRoleAdmin, false, AllRights},
		{types.TenantRoleOwner, false, AllRights},
		{"unknown", true, 0},
	} {
		if got := AllowedRights(tc.role, tc.creator); got != tc.want {
			t.Errorf("%v: got %v", tc, got)
		}
	}
	deny, onlyManage, download := KBRight(0), Manage, Read|Download
	if EffectiveRights(AllRights, &deny, AllRights) != 0 ||
		EffectiveRights(AllRights, &onlyManage, AllRights) != Manage ||
		EffectiveRights(Ask, &download, Ask|Read) != Read ||
		EffectiveRights(AllRights, nil, AllRights) != AllRights&^Manage ||
		EffectiveRights(Edit|Download, nil, AllRights) != 0 {
		t.Fatal("incorrect inheritance or role cap")
	}
}

func TestKBPolicyValidation(t *testing.T) {
	for _, rule := range []KBRule{{"fixed", Download}, {"fixed", Edit}, {"fixed", 0}, {"fixed", 32}, {"deny", Ask}, {"inherit", Read}, {"unknown", 0}} {
		if rule.Valid(AllRights, false) {
			t.Errorf("accepted %+v", rule)
		}
	}
	if (KBRule{"default", Manage}).Valid(AllRights, true) || (KBRule{"fixed", Read | Edit}).Valid(Ask|Read, false) {
		t.Fatal("granted above role cap")
	}
	for _, r := range []KBRight{Ask, Read, Read | Download, Read | Edit, Manage, AllRights} {
		if !(KBRule{"fixed", r}).Valid(AllRights, false) {
			t.Errorf("rejected %d", r)
		}
	}
}

type testDocumentPolicy map[string]KBRight

func (p testDocumentPolicy) DocumentRights(context.Context, []string) (map[string]KBRight, error) {
	return p, nil
}

func (p testDocumentPolicy) TransferTargets(context.Context, string, []string) (map[string]bool, error) {
	return map[string]bool{"dst": true}, nil
}

func TestKBPolicyRightsDoNotEscalate(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	caller := types.Caller{TenantID: 1, UserID: "member", Role: types.TenantRoleAdmin}
	kb := &types.KnowledgeBase{ID: "kb", TenantID: 1}
	ctx := types.WithCaller(context.Background(), caller)
	req := KBRequest{Caller: caller, Right: Download}
	_, err := ResolveKB(ctx, req, kb, types.OrgRoleEditor, nil, nil)
	require.ErrorIs(t, err, ErrPolicyUnavailable)
	policy := testDocumentPolicy{"kb": Read | Download}
	ctx = logger.CloneContext(WithDocumentPolicies(ctx, policy))
	grant, err := ResolveKB(ctx, req, kb, types.OrgRoleEditor, nil, nil)
	require.NoError(t, err)
	scoped := grant.Context(ctx)
	require.True(t, HasKBGrant(scoped, "kb", 1, types.OrgRoleViewer))
	require.False(t, HasKBGrant(scoped, "kb", 1, types.OrgRoleEditor))
	req.Right = 0
	_, err = ResolveKB(scoped, req, kb, types.OrgRoleEditor, nil, nil)
	require.ErrorIs(t, err, ErrForbidden)
	policy["kb"] = Manage
	allowed, err := NewKBPermissions(scoped, nil).Check("kb", 1, types.OrgRoleViewer)
	require.NoError(t, err)
	require.False(t, allowed)
	req.Right = Overview
	grant, err = ResolveKB(ctx, req, kb, types.OrgRoleViewer, nil, nil)
	require.NoError(t, err)
	require.False(t, HasKBGrant(grant.Context(ctx), "kb", 1, types.OrgRoleViewer))
	policy["kb"] = Ask
	_, err = ResolveKB(ctx, req, kb, types.OrgRoleViewer, nil, nil)
	require.ErrorIs(t, err, ErrForbidden)
}

func TestKBPolicyTransferRequiresOriginalAndProtectedDestination(t *testing.T) {
	source, target := &types.KnowledgeBase{ID: "src", TenantID: 1}, &types.KnowledgeBase{ID: "dst", TenantID: 1}
	caller := types.Caller{TenantID: 1, UserID: "u", Role: types.TenantRoleContributor}
	policy := testDocumentPolicy{"src": Read | Edit, "dst": Read | Edit}
	ctx := WithDocumentPolicies(types.WithCaller(context.Background(), caller), policy)
	for _, kb := range []*types.KnowledgeBase{source, target} {
		grant, err := ResolveKB(ctx, KBRequest{Caller: caller}, kb, types.OrgRoleEditor, nil, nil)
		require.NoError(t, err)
		ctx = grant.WithGrant(ctx)
	}
	transfer := func(op KBTransferOperation) error {
		_, err := WithKBTransfer(ctx, source, target, op, "task", false)
		return err
	}
	require.ErrorIs(t, transfer(KBTransferMove), ErrForbidden)
	require.ErrorIs(t, transfer(KBTransferClone), ErrForbidden)
	policy["src"] |= Download
	require.NoError(t, transfer(KBTransferMove))
	require.NoError(t, transfer(KBTransferClone))
	policy["dst"] = Read
	require.ErrorIs(t, transfer(KBTransferMove), ErrForbidden)
	delete(policy, "dst")
	require.ErrorIs(t, transfer(KBTransferClone), ErrForbidden)
}

type documentFileOrigins struct {
	fileCatalog
	ids []string
}

func (f documentFileOrigins) GetMessageFileBindings(context.Context, uint64, string, string) (*types.MessageFileBindings, error) {
	return &types.MessageFileBindings{KnowledgeBaseIDs: f.ids}, nil
}

func TestKBPolicyFileProxyRechecksBindings(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	policy := testDocumentPolicy{"kb": Read | Download}
	ctx := WithDocumentPolicies(context.Background(), policy)
	origins := documentFileOrigins{ids: []string{"kb"}}
	require.NoError(t, CheckFileOrigins(ctx, origins, 1, "resource", ""))
	policy["kb"] = Read
	require.ErrorIs(t, CheckFileOrigins(ctx, origins, 1, "resource", "message"), ErrForbidden)
	require.ErrorIs(t, CheckFileOrigins(ctx, documentFileOrigins{}, 1, "unbound", ""), ErrForbidden)
	require.ErrorIs(t, CheckFileOrigins(ctx, fileCatalog{}, 1, "path", ""), ErrForbidden)
}

func TestKBPolicyOldFileLinksCannotReuseAReadGrant(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	caller := types.Caller{TenantID: 1, UserID: "member", Role: types.TenantRoleContributor}
	policy := testDocumentPolicy{"kb": Read | Download}
	ctx := WithDocumentPolicies(types.WithCaller(context.Background(), caller), policy)
	grant, err := ResolveKB(ctx, KBRequest{Caller: caller}, &types.KnowledgeBase{ID: "kb", TenantID: 1}, types.OrgRoleViewer, nil, nil)
	require.NoError(t, err)
	ctx = grant.Context(ctx)
	const ref = "resource://AbCdEfGhIjKlMnOpQrStUv"
	catalog := documentFileOrigins{fileCatalog{&types.StoredResource{TenantID: 1, PhysicalPath: "local://1/exports/a.png", OriginalName: "a.png"}}, []string{"kb"}}
	msg := &types.Message{ID: "msg", AgentTenantID: 1, Role: "assistant", Content: "![a](" + ref + ")"}
	for _, download := range []bool{true, false} {
		if !download {
			policy["kb"] = Read
		}
		_, kbErr := ResolveKBFile(ctx, grant, "kb", ref, catalog, &fileBinding{allowed: true})
		_, msgErr := AuthorizeMessageFile(ctx, msg, ref, nil, catalog, MessageKBShareAuthorizer{})
		if download {
			require.NoError(t, kbErr)
			require.NoError(t, msgErr)
		} else {
			require.ErrorIs(t, kbErr, ErrForbidden)
			require.ErrorIs(t, msgErr, ErrForbidden)
		}
	}
}
