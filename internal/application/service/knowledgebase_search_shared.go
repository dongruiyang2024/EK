package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/types"
)

// fetchKnowledgeData gets knowledge data in batch.
func (s *knowledgeBaseService) fetchKnowledgeData(ctx context.Context,
	tenantID uint64,
	knowledgeIDs []string,
) (map[string]*types.Knowledge, error) {
	knowledges, err := s.kgRepo.GetKnowledgeBatch(ctx, tenantID, knowledgeIDs)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"tenant_id":     tenantID,
			"knowledge_ids": knowledgeIDs,
		})
		return nil, err
	}

	knowledgeMap := make(map[string]*types.Knowledge, len(knowledges))
	for _, knowledge := range knowledges {
		knowledgeMap[knowledge.ID] = knowledge
	}

	return knowledgeMap, nil
}

// fetchKnowledgeDataWithShared gets knowledge data in batch, including knowledge
// from KBs authorized for the original caller. Initial tenant-scoped rows
// require the same permission check as cross-tenant expansion.
func (s *knowledgeBaseService) fetchKnowledgeDataWithShared(ctx context.Context,
	tenantID uint64,
	knowledgeIDs []string,
) (map[string]*types.Knowledge, error) {
	rows, err := s.fetchKnowledgeData(ctx, tenantID, knowledgeIDs)
	if err != nil {
		return nil, err
	}
	permissions := kbReadPermissions(ctx, s.kbShareService)
	knowledgeMap := make(map[string]*types.Knowledge, len(rows))
	appendAllowed := func(k *types.Knowledge) error {
		if k == nil {
			return nil
		}
		allowed, err := permissions.CheckSearch(k.KnowledgeBaseID, k.TenantID)
		if err != nil && access.KBPolicyPreviewEnabled() {
			return err
		}
		if err == nil && allowed {
			knowledgeMap[k.ID] = k
		}
		return nil
	}
	for _, k := range rows {
		if err := appendAllowed(k); err != nil {
			return nil, err
		}
	}
	// Knowledge of org-shared KBs lives in the sharing workspace. Fetch all
	// of it in one query; it used to be one query per ID, serially.
	missing := s.findMissingIDs(knowledgeIDs, func(id string) bool { return rows[id] != nil })
	if len(missing) == 0 {
		return knowledgeMap, nil
	}
	crossRows, err := s.kgRepo.GetKnowledgeBatchByIDOnly(ctx, missing)
	if err != nil {
		return nil, err
	}
	for _, k := range crossRows {
		if err := appendAllowed(k); err != nil {
			return nil, err
		}
	}
	return knowledgeMap, nil
}

// listChunksByIDWithShared fetches chunks by IDs, including chunks from shared KBs the user has access to.
func (s *knowledgeBaseService) listChunksByIDWithShared(ctx context.Context,
	tenantID uint64,
	chunkIDs []string,
) ([]*types.Chunk, error) {
	rows, err := s.chunkRepo.ListChunksByID(ctx, tenantID, chunkIDs)
	if err != nil {
		return nil, err
	}
	permissions := kbReadPermissions(ctx, s.kbShareService)
	chunks := make([]*types.Chunk, 0, len(rows))
	foundSet := make(map[string]bool)
	appendAllowed := func(c *types.Chunk) error {
		if c == nil || foundSet[c.ID] {
			return nil
		}
		allowed, err := permissions.CheckSearch(c.KnowledgeBaseID, c.TenantID)
		if err != nil && access.KBPolicyPreviewEnabled() {
			return err
		}
		if err == nil && allowed {
			chunks = append(chunks, c)
			foundSet[c.ID] = true
		}
		return nil
	}
	for _, c := range rows {
		if err := appendAllowed(c); err != nil {
			return nil, err
		}
		if c != nil {
			foundSet[c.ID] = true
		}
	}
	missing := s.findMissingIDs(chunkIDs, func(id string) bool { return foundSet[id] })
	if len(missing) == 0 {
		return chunks, nil
	}
	crossChunks, err := s.chunkRepo.ListChunksByIDOnly(ctx, missing)
	if err != nil {
		logger.Warnf(ctx, "[listChunksByIDWithShared] Failed to fetch chunks by ID only: %v", err)
		return nil, err
	}
	for _, c := range crossChunks {
		if err := appendAllowed(c); err != nil {
			return nil, err
		}
	}
	return chunks, nil
}

// findMissingIDs returns IDs from the input slice that are not found by the exists predicate.
func (s *knowledgeBaseService) findMissingIDs(ids []string, exists func(string) bool) []string {
	var missing []string
	for _, id := range ids {
		if !exists(id) {
			missing = append(missing, id)
		}
	}
	return missing
}
