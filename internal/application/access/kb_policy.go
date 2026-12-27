package access

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Tencent/WeKnora/internal/types"
)

// Opt in only in an isolated environment until chat and history are covered.
func KBPolicyPreviewEnabled() bool {
	return types.EKStandardEnabled() || os.Getenv("EK_KB_PERMISSIONS_PREVIEW") == "true"
}

type KBRight uint8

const (
	Ask KBRight = 1 << iota
	Read
	Download
	Edit
	Manage
	AllRights = Ask | Read | Download | Edit | Manage
)

var ErrInvalidRule = errors.New("invalid knowledge base permission rule")
var ErrStaleRule = errors.New("knowledge base permissions changed")

func AllowedRights(role types.TenantRole, creator bool) KBRight {
	switch role {
	case types.TenantRoleOwner, types.TenantRoleAdmin:
		return AllRights
	case types.TenantRoleContributor:
		if creator {
			return AllRights
		}
		return AllRights &^ Manage
	case types.TenantRoleViewer:
		return Ask | Read
	default:
		return 0
	}
}

// A nil personal rule inherits. An explicit zero remains denied even when
// workspace defaults expand. Existing grants never override a role downgrade.
func EffectiveRights(defaults KBRight, personal *KBRight, allowed KBRight) KBRight {
	rights := defaults &^ Manage
	if personal != nil {
		rights = *personal
	}
	rights &= allowed
	if rights&Read == 0 {
		rights &^= Download | Edit
	}
	return rights
}

type KBRule struct {
	Mode   string  `json:"mode"`
	Rights KBRight `json:"rights"`
}

func (rule KBRule) Valid(allowed KBRight, defaults bool) bool {
	if rule.Rights&^allowed != 0 || (rule.Rights&(Download|Edit) != 0 && rule.Rights&Read == 0) {
		return false
	}
	if defaults {
		return rule.Mode == "default" && rule.Rights&Manage == 0
	}
	switch rule.Mode {
	case "deny", "inherit":
		return rule.Rights == 0
	case "fixed":
		return rule.Rights != 0
	}
	return false
}

// DocumentPolicies returns entries only for KBs initialized with a policy.
// A zero entry is an explicit denial, not a legacy KB.
type DocumentPolicies interface {
	DocumentRights(ctx context.Context, ids []string) (map[string]KBRight, error)
	TransferTargets(ctx context.Context, source string, targets []string) (map[string]bool, error)
}

func WithDocumentPolicies(ctx context.Context, lookup DocumentPolicies) context.Context {
	return context.WithValue(ctx, types.DocumentPoliciesContextKey, lookup)
}

var ErrPolicyUnavailable = errors.New("cannot verify document permissions")

func LookupRights(ctx context.Context, ids []string) (map[string]KBRight, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	lookup, _ := ctx.Value(types.DocumentPoliciesContextKey).(DocumentPolicies)
	if lookup == nil {
		if KBPolicyPreviewEnabled() {
			return nil, ErrPolicyUnavailable
		}
		return nil, nil
	}
	rights, err := lookup.DocumentRights(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPolicyUnavailable, err)
	}
	return rights, nil
}

// CheckDocumentRight never replaces API-key, tenant or resource checks.
// For an uninitialized KB the caller still applies the existing RBAC guards.
func CheckDocumentRight(ctx context.Context, id string, required KBRight) (bool, error) {
	rights, err := LookupRights(ctx, []string{id})
	if err != nil {
		return false, err
	}
	value, managed := rights[id]
	if managed && value&required != required {
		return true, ErrForbidden
	}
	return managed, nil
}

// VisibleDocuments applies the response boundary without changing stored rows
// or the objects used by background parsing and download jobs.
func VisibleDocuments(rows []*types.Knowledge, rights map[string]KBRight) []*types.Knowledge {
	if len(rights) == 0 {
		return rows
	}
	visible := make([]*types.Knowledge, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		if value, managed := rights[row.KnowledgeBaseID]; managed {
			row = DocumentView(row, value)
			if row == nil {
				continue
			}
		}
		visible = append(visible, row)
	}
	return visible
}

func DocumentView(row *types.Knowledge, value KBRight) *types.Knowledge {
	if row == nil || value&Read == 0 {
		return nil
	}
	if value&Download != 0 {
		return row
	}
	view := *row
	view.FilePath, view.FileHash = "", ""
	return &view
}
