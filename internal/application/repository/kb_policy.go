package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrLastKBManager = errors.New("请先将知识库管理权交给其他成员")

const policyAction types.AuditAction = "kb.permissions_changed"
const policyScope = "kb_permissions"

type KBPolicyRepository struct{ db *gorm.DB }

func NewKBPolicyRepository(db *gorm.DB) *KBPolicyRepository { return &KBPolicyRepository{db} }

// The default row owns the revision. Each personal rule is tied to one
// membership, not the account that could be invited again after removal.
type kbPermissionRule struct {
	TenantID uint64
	KBID     string
	MemberID uint64
	Rights   access.KBRight
}

func (kbPermissionRule) TableName() string { return "kb_permission_rules" }

type KBPolicyMember struct {
	ID        uint64           `json:"id,string"`
	Username  string           `json:"name"`
	Role      types.TenantRole `json:"role"`
	Self      bool             `json:"self"`
	Allowed   access.KBRight   `json:"allowed"`
	Effective access.KBRight   `json:"effective"`
	Rule      access.KBRule    `json:"rule"`
	UserID    string           `json:"-"`
}

type KBPolicy struct {
	Revision uint64           `json:"revision"`
	Defaults access.KBRight   `json:"defaults"`
	Members  []KBPolicyMember `json:"members"`
	History  []types.AuditLog `json:"history"`
}

type KBPolicyUpdate struct {
	Revision uint64          `json:"revision" binding:"required"`
	Subject  string          `json:"subject" binding:"required"` // "default" or tenant_members.id
	Mode     string          `json:"mode" binding:"required"`
	Rights   *access.KBRight `json:"rights" binding:"required"`
}

// Only administrative writes take this lock. Membership changes, KB creation
// and rule changes must not each observe a different remaining manager.
func lockPolicyTenant(tx *gorm.DB, tenantID uint64) error {
	return tx.Clauses(forUpdateClause()).Select("id").Where("id = ?", tenantID).Take(&types.Tenant{}).Error
}

func createKBWithPolicy(tx *gorm.DB, kb *types.KnowledgeBase) error {
	if err := lockPolicyTenant(tx, kb.TenantID); err != nil {
		return err
	}
	var m types.TenantMember
	err := tx.Joins("JOIN users u ON u.id=tenant_members.user_id AND u.deleted_at IS NULL AND u.is_active = ?", true).
		Where("tenant_members.tenant_id = ? AND tenant_members.user_id = ? AND tenant_members.status = ?", kb.TenantID, kb.CreatorID, types.TenantMemberStatusActive).Take(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return access.ErrForbidden
	}
	if err != nil {
		return err
	}
	if access.AllowedRights(m.Role, true)&access.Manage == 0 {
		return access.ErrForbidden
	}
	if err := tx.Create(kb).Error; err != nil {
		return err
	}
	return tx.Create([]kbPermissionRule{
		{TenantID: kb.TenantID, KBID: kb.ID},
		{TenantID: kb.TenantID, KBID: kb.ID, MemberID: m.ID, Rights: access.AllRights},
	}).Error
}

// Read members, grants and the policy revision in a single database snapshot.
// The caller's execution tenant and client-supplied role are not authority.
func policySnapshot(db *gorm.DB, kbID string) (*KBPolicy, error) {
	ctx := db.Statement.Context
	caller := types.CallerFromContext(ctx)
	_, machine := types.TenantAPIKeyScopeFromContext(ctx)
	if !access.KBPolicyPreviewEnabled() || machine || caller.UserID == "" || types.IsSyntheticUserID(caller.UserID) || caller.TenantID == 0 || kbID == "" {
		return nil, access.ErrForbidden
	}
	var rows []struct {
		ID                          uint64
		Username, UserID, CreatorID string
		Role                        types.TenantRole
		Personal                    *access.KBRight
		Defaults                    access.KBRight
		Revision                    uint64
	}
	q := db.Table("knowledge_bases AS k").
		Select("m.id, m.user_id, m.role, u.username, k.creator_id, p.rights AS personal, d.rights AS defaults, d.revision").
		Joins("JOIN kb_permission_rules d ON d.tenant_id=k.tenant_id AND d.kb_id=k.id AND d.member_id=0").
		Joins("JOIN tenant_members m ON m.tenant_id=k.tenant_id AND m.deleted_at IS NULL AND m.status=?", types.TenantMemberStatusActive).
		Joins("JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL AND u.is_active=?", true).
		Joins("LEFT JOIN kb_permission_rules p ON p.tenant_id=k.tenant_id AND p.kb_id=k.id AND p.member_id=m.id").
		Where("k.tenant_id=? AND k.id=? AND k.deleted_at IS NULL AND k.is_temporary=?", caller.TenantID, kbID, false)
	if err := q.Order("m.id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := &KBPolicy{}
	authorized := false
	for _, row := range rows {
		allowed := access.AllowedRights(row.Role, row.UserID == row.CreatorID)
		m := KBPolicyMember{
			ID: row.ID, Username: row.Username, UserID: row.UserID, Role: row.Role,
			Self: row.UserID == caller.UserID, Allowed: allowed,
			Effective: access.EffectiveRights(row.Defaults, row.Personal, allowed),
		}
		m.Rule.Mode = "inherit"
		if row.Personal != nil {
			m.Rule = access.KBRule{Mode: "fixed", Rights: *row.Personal}
			if *row.Personal == 0 {
				m.Rule.Mode = "deny"
			}
		}
		if m.Self && m.Effective&access.Manage != 0 {
			authorized = true
		}
		result.Members = append(result.Members, m)
		result.Defaults = row.Defaults
		result.Revision = row.Revision
	}
	if !authorized {
		return nil, access.ErrForbidden
	}
	return result, nil
}

func (r *KBPolicyRepository) Get(ctx context.Context, kbID string) (*KBPolicy, error) {
	db := r.db.WithContext(ctx)
	policy, err := policySnapshot(db, kbID)
	if err != nil {
		return nil, err
	}
	err = db.Where("tenant_id=? AND scope_type=? AND scope_id=? AND action=?", types.CallerFromContext(ctx).TenantID, policyScope, kbID, policyAction).
		Order("id DESC").Limit(50).Find(&policy.History).Error
	if err != nil {
		return nil, err
	}
	return policy, nil
}

func (r *KBPolicyRepository) Update(ctx context.Context, kbID string, change KBPolicyUpdate) error {
	caller := types.CallerFromContext(ctx)
	if !access.KBPolicyPreviewEnabled() || caller.TenantID == 0 || caller.UserID == "" {
		return access.ErrForbidden
	}
	if change.Rights == nil {
		return access.ErrInvalidRule
	}
	next := access.KBRule{Mode: change.Mode, Rights: *change.Rights}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyTenant(tx, caller.TenantID); err != nil {
			return err
		}
		policy, err := policySnapshot(tx, kbID)
		if err != nil {
			return err
		}
		if policy.Revision != change.Revision {
			return access.ErrStaleRule
		}
		var actor, subject KBPolicyMember
		for _, m := range policy.Members {
			if m.Self {
				actor = m
			}
			if strconv.FormatUint(m.ID, 10) == change.Subject {
				subject = m
			}
		}
		defaults := change.Subject == "default"
		before := subject.Rule
		allowed := subject.Allowed
		if defaults {
			before = access.KBRule{Mode: "default", Rights: policy.Defaults}
			allowed = access.AllRights &^ access.Manage
		} else if subject.ID == 0 || subject.Self {
			return access.ErrForbidden
		}
		if !next.Valid(allowed, defaults) {
			return access.ErrInvalidRule
		}
		if before == next {
			return nil
		}

		// A compare-and-swap also prevents an older editor from overwriting a
		// newer change. Roll it back if either the rule or the audit insert fails.
		updates := map[string]any{"revision": gorm.Expr("revision + 1")}
		if defaults {
			updates["rights"] = next.Rights
		}
		res := tx.Model(&kbPermissionRule{}).Where("tenant_id=? AND kb_id=? AND member_id=0 AND revision=?", caller.TenantID, kbID, change.Revision).Updates(updates)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return access.ErrStaleRule
		}
		if !defaults {
			if next.Mode == "inherit" {
				err = tx.Where("tenant_id=? AND kb_id=? AND member_id=?", caller.TenantID, kbID, subject.ID).Delete(&kbPermissionRule{}).Error
			} else {
				rule := kbPermissionRule{TenantID: caller.TenantID, KBID: kbID, MemberID: subject.ID, Rights: next.Rights}
				err = tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "kb_id"}, {Name: "member_id"}},
					DoUpdates: clause.AssignmentColumns([]string{"rights"}),
				}).Create(&rule).Error
			}
			if err != nil {
				return err
			}
		}
		detailsMap := map[string]any{"actor": actor.Username, "member": subject.Username, "before": before, "after": next}
		if defaults {
			var affected []string
			for _, m := range policy.Members {
				if m.Rule.Mode == "inherit" && m.Effective != access.EffectiveRights(next.Rights, nil, m.Allowed) {
					affected = append(affected, strconv.FormatUint(m.ID, 10))
				}
			}
			detailsMap["affected"] = affected
		}
		details, err := json.Marshal(detailsMap)
		if err != nil {
			return err
		}
		return tx.Create(&types.AuditLog{
			TenantID: caller.TenantID, ActorUserID: actor.UserID, ActorRole: string(actor.Role),
			Action: policyAction, ScopeType: policyScope, ScopeID: kbID,
			TargetID: change.Subject, TargetUserID: subject.UserID,
			Outcome: types.AuditOutcomeSuccess, Details: details,
		}).Error
	})
}

// Preserve at least one eligible manager when an account or a membership
// changes. All workspaces of a disabled account are locked in the same order.
func guardPolicyManagers(db *gorm.DB, tenantID uint64, userID string, mutate func(*gorm.DB) error) error {
	if !access.KBPolicyPreviewEnabled() {
		return mutate(db)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		ids := []uint64{tenantID}
		if tenantID == 0 {
			ids = nil
			if err := tx.Model(&types.TenantMember{}).Where("user_id=?", userID).Order("tenant_id").Pluck("tenant_id", &ids).Error; err != nil {
				return err
			}
		}
		for _, id := range ids {
			if err := lockPolicyTenant(tx, id); err != nil {
				return err
			}
		}
		if err := mutate(tx); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		var missing int64
		err := tx.Table("kb_permission_rules d").
			Joins("JOIN knowledge_bases k ON k.id=d.kb_id AND k.tenant_id=d.tenant_id AND k.deleted_at IS NULL").
			Where("d.member_id=0 AND d.tenant_id IN ?", ids).
			Where(`NOT EXISTS (
      SELECT 1 FROM kb_permission_rules p
      JOIN tenant_members m ON m.id=p.member_id AND m.tenant_id=p.tenant_id
      JOIN users u ON u.id=m.user_id
      WHERE p.kb_id=d.kb_id AND p.tenant_id=d.tenant_id AND (p.rights & ?) <> 0
      AND m.deleted_at IS NULL AND m.status=? AND u.deleted_at IS NULL AND u.is_active=?
      AND (m.role IN ? OR (m.role=? AND m.user_id=k.creator_id))
    )`, int(access.Manage), types.TenantMemberStatusActive, true, []types.TenantRole{types.TenantRoleOwner, types.TenantRoleAdmin}, types.TenantRoleContributor).Count(&missing).Error
		if err != nil {
			return err
		}
		if missing != 0 {
			return ErrLastKBManager
		}
		return nil
	})
}

func updateOwnerMembership(db *gorm.DB, tenantID uint64, userID string, mutate func(*gorm.DB) error) error {
	if !access.KBPolicyPreviewEnabled() {
		return db.Transaction(mutate)
	}
	return guardPolicyManagers(db, tenantID, userID, mutate)
}

// Keep the default row even if no membership matches. Filtering it out would
// incorrectly classify an inactive, cross-space or machine caller as legacy.
func (r *KBPolicyRepository) DocumentRights(ctx context.Context, ids []string) (map[string]access.KBRight, error) {
	caller := types.CallerFromContext(ctx)
	_, machine := types.TenantAPIKeyScopeFromContext(ctx)
	var rows []struct {
		KBID      string
		TenantID  uint64
		CreatorID string
		Role      types.TenantRole
		Defaults  access.KBRight
		Personal  *access.KBRight
	}
	err := r.db.WithContext(ctx).Table("kb_permission_rules d").
		Select("d.kb_id, d.tenant_id, d.rights AS defaults, k.creator_id, m.role, p.rights AS personal").
		Joins("LEFT JOIN knowledge_bases k ON k.id=d.kb_id AND k.tenant_id=d.tenant_id AND k.deleted_at IS NULL").
		Joins("LEFT JOIN users u ON u.id=? AND u.deleted_at IS NULL AND u.is_active=?", caller.UserID, true).
		Joins("LEFT JOIN tenant_members m ON m.tenant_id=k.tenant_id AND m.user_id=u.id AND m.deleted_at IS NULL AND m.status=?", types.TenantMemberStatusActive).
		Joins("LEFT JOIN kb_permission_rules p ON p.tenant_id=d.tenant_id AND p.kb_id=d.kb_id AND p.member_id=m.id").
		Where("d.member_id=0 AND d.kb_id IN ?", ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]access.KBRight, len(ids))
	// Standard installations must not silently inherit workspace-wide access
	// for a missing or not yet reviewed legacy policy.
	if types.EKStandardEnabled() {
		for _, id := range ids {
			result[id] = 0
		}
	}
	for _, row := range rows {
		result[row.KBID] = 0
		if machine || caller.TenantID != row.TenantID || caller.UserID == "" || types.IsSyntheticUserID(caller.UserID) {
			continue
		}
		allowed := access.AllowedRights(row.Role, caller.UserID == row.CreatorID)
		result[row.KBID] = access.EffectiveRights(row.Defaults, row.Personal, allowed)
	}
	return result, nil
}

// TransferTargets compares saved defaults as well as both sets of overrides.
// A target inheriting a default can widen access for a denied source member.
// Comparing the saved rules also protects future members and role changes.
func (r *KBPolicyRepository) TransferTargets(ctx context.Context, source string, targets []string) (map[string]bool, error) {
	ids := append([]string{source}, targets...)
	var rules []kbPermissionRule
	if err := r.db.WithContext(ctx).Where("tenant_id=? AND kb_id IN ?", types.CallerFromContext(ctx).TenantID, ids).Find(&rules).Error; err != nil {
		return nil, err
	}
	byKB := make(map[string]map[uint64]access.KBRight)
	for _, row := range rules {
		if byKB[row.KBID] == nil {
			byKB[row.KBID] = make(map[uint64]access.KBRight)
		}
		byKB[row.KBID][row.MemberID] = row.Rights & (access.Ask | access.Read | access.Download)
	}
	allowed := make(map[string]bool)
	for _, id := range targets {
		allowed[id] = containedAudience(byKB[source], byKB[id])
	}
	return allowed, nil
}

func containedAudience(source, target map[uint64]access.KBRight) bool {
	sourceDefault, ok := source[0]
	if !ok {
		return false
	}
	targetDefault, ok := target[0]
	if !ok {
		return false
	}
	for member, rights := range target {
		existing, found := source[member]
		if !found {
			existing = sourceDefault
		}
		if rights&^existing != 0 {
			return false
		}
	}
	for member, rights := range source {
		if _, found := target[member]; !found && targetDefault&^rights != 0 {
			return false
		}
	}
	return true
}
