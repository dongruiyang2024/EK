package access

import (
	"context"
	"slices"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
)

// Explicit selections are atomic. Automatic agent selections may shrink to
// zero. Tags and tool calls expose document details and also require Read.
func SelectQABases(ctx context.Context, ids []string, tags []types.TagScope, explicit, tools bool) ([]string, error) {
	if !KBPolicyPreviewEnabled() {
		return ids, nil
	}
	all := slices.Clone(ids)
	for _, tag := range tags {
		all = append(all, tag.KnowledgeBaseID)
	}
	rights, err := LookupRights(ctx, all)
	if err != nil {
		return nil, err
	}
	required := Ask
	if tools {
		required |= Read
	}
	allowed := make([]string, 0, len(ids))
	for _, id := range ids {
		if value, managed := rights[id]; managed && value&required != required {
			if explicit {
				return nil, apperrors.NewForbiddenError("无权使用所选知识库提问")
			}
			continue
		}
		allowed = append(allowed, id)
	}
	for _, tag := range tags {
		if value, managed := rights[tag.KnowledgeBaseID]; managed && value&(Ask|Read) != Ask|Read {
			return nil, apperrors.NewForbiddenError("无权使用所选标签提问")
		}
	}
	return allowed, nil
}

type qaSearchScope struct {
	caller types.Caller
	ids    []string
}

// WithQASearch is used only for target resolution and hybrid retrieval.
// It does not grant document reads, including to the same caller.
func WithQASearch(ctx context.Context, ids []string) context.Context {
	if !KBPolicyPreviewEnabled() {
		return ctx
	}
	return context.WithValue(ctx, types.KBQAScopeContextKey, qaSearchScope{types.CallerFromContext(ctx), slices.Clone(ids)})
}

func (p *KBPermissions) CheckSearch(id string, owner uint64) (bool, error) {
	scope, qa := p.ctx.Value(types.KBQAScopeContextKey).(qaSearchScope)
	if !qa {
		return p.Check(id, owner, types.OrgRoleViewer)
	}
	if scope.caller != p.caller || !slices.Contains(scope.ids, id) {
		return false, nil
	}
	return p.check(id, owner, types.OrgRoleViewer, Ask)
}
