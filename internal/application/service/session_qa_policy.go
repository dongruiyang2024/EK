package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"

	"github.com/Tencent/WeKnora/internal/application/access"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
)

// Recheck before model calls, including after merge has added context.
// Only the retrieval stage receives an Ask-scoped context. The raw search
// endpoint and the file APIs continue to require Read.
func checkQAStage(ctx context.Context, cm *types.ChatManage, stage types.EventType) (bool, error) {
	if !access.KBPolicyPreviewEnabled() {
		return false, nil
	}
	var hits []*types.SearchResult
	switch stage {
	case types.QUERY_UNDERSTAND, types.CHUNK_SEARCH_PARALLEL:
	case types.CHUNK_RERANK:
		hits = cm.SearchResult
	case types.INTO_CHAT_MESSAGE, types.CHAT_COMPLETION_STREAM:
		hits = cm.MergeResult
	default:
		return false, nil
	}
	rights, err := access.LookupRights(ctx, cm.SearchTargets.GetAllKnowledgeBaseIDs())
	if err != nil {
		return false, err
	}
	denied := apperrors.NewForbiddenError("无法使用所选资料提问")
	restricted := false
	for _, target := range cm.SearchTargets {
		if target == nil || target.KnowledgeBaseID == "" {
			return false, denied
		}
		value, managed := rights[target.KnowledgeBaseID]
		if !managed {
			continue
		}
		if value&access.Ask == 0 {
			return false, denied
		}
		if value&access.Read == 0 {
			if target.Type != types.SearchTargetTypeKnowledgeBase || len(target.TagIDs)+len(target.ScopeTagIDs) != 0 {
				return false, denied
			}
			restricted = true
		}
	}
	for _, h := range cm.History {
		for _, id := range h.SourceKBIDs {
			if !cm.SearchTargets.ContainsKB(id) || rights[id]&access.Ask == 0 {
				return false, denied
			}
		}
	}
	for i, hit := range hits {
		if hit == nil {
			return false, denied
		}
		if hit.KnowledgeBaseID == "" && cm.WebSearchEnabled && hit.ChunkType == string(types.ChunkTypeWebSearch) && hit.KnowledgeSource == "web_search" && hit.MatchType == types.MatchTypeWebSearch {
			continue
		}
		if !qaHitInScope(cm.SearchTargets, hit) {
			return false, denied
		}
		hit = scopedImageEvidence(hit)
		hits[i] = hit
		for _, source := range hit.CitationSources {
			if source == nil || source.KnowledgeBaseID != hit.KnowledgeBaseID || source.KnowledgeID != hit.KnowledgeID {
				return false, denied
			}
		}
		value, managed := rights[hit.KnowledgeBaseID]
		if !managed || stage == types.CHUNK_RERANK {
			continue
		}
		if stage == types.CHAT_COMPLETION_STREAM {
			// A prepared prompt cannot be reclassified after access is revoked.
			if !hit.Restricted && (value&access.Read == 0 || value&access.Download == 0 && !hit.TextOnly) {
				return false, denied
			}
			restricted = restricted || hit.Restricted
			continue
		}
		if value&access.Read == 0 {
			hits[i] = &types.SearchResult{
				ID: fmt.Sprintf("source-%d", i+1), Seq: i + 1, Restricted: true,
				KnowledgeBaseID: hit.KnowledgeBaseID,
				Content:         qaResourceURL.ReplaceAllString(hit.Content, ""),
			}
		} else if value&access.Download == 0 {
			text := textReference(hit)
			for _, source := range hit.CitationSources {
				text.CitationSources = append(text.CitationSources, textReference(source))
			}
			hits[i] = text
		}
	}
	return restricted, nil
}

// Old merged references can contain images from a different document.
// Keep only evidence with a verifiable owner, without editing the stored row.
func scopedImageEvidence(hit *types.SearchResult) *types.SearchResult {
	if len(hit.MatchedImages) == 0 {
		return hit
	}
	view := *hit
	view.MatchedImages = nil
	for _, image := range hit.MatchedImages {
		if image.KnowledgeBaseID != "" && image.KnowledgeID != "" && image.KnowledgeBaseID == hit.KnowledgeBaseID && image.KnowledgeID == hit.KnowledgeID {
			view.MatchedImages = append(view.MatchedImages, image)
		}
	}
	return &view
}

// Keep the parsed passage and document identity. Skip storage metadata,
// images and source locators that would trigger an original-file preview.
func textReference(hit *types.SearchResult) *types.SearchResult {
	return &types.SearchResult{
		TextOnly: true, ID: hit.ID, KnowledgeID: hit.KnowledgeID, KnowledgeBaseID: hit.KnowledgeBaseID,
		KnowledgeTitle: hit.KnowledgeTitle, KnowledgeFilename: hit.KnowledgeFilename,
		Content: qaResourceURL.ReplaceAllString(hit.Content, ""), ContentRewritten: hit.ContentRewritten,
		ChunkType: hit.ChunkType, ChunkIndex: hit.ChunkIndex, SubChunkID: hit.SubChunkID,
		Score: hit.Score, MatchType: hit.MatchType, Seq: hit.Seq,
	}
}

func qaHitInScope(targets types.SearchTargets, hit *types.SearchResult) bool {
	for _, target := range targets {
		if hit.KnowledgeBaseID != target.KnowledgeBaseID {
			continue
		}
		if target.Type == types.SearchTargetTypeKnowledgeBase || slices.Contains(target.KnowledgeIDs, hit.KnowledgeID) {
			return true
		}
	}
	return false
}

var qaResourceURL = regexp.MustCompile(`(?i)(?:(?:https?|file|resource|local|minio|s3|cos|oss)://|/api/v1/files/)[^\s<>"')\]]+`)

func publicQAReferences(hits []*types.SearchResult) []*types.SearchResult {
	refs := make([]*types.SearchResult, len(hits))
	for i, hit := range hits {
		if hit != nil && hit.Restricted {
			refs[i] = &types.SearchResult{Restricted: true, Seq: hit.Seq}
		} else {
			refs[i] = hit
		}
	}
	return refs
}

// A direct search may rerank passages without generating an answer. Check
// Read both before reranking and before returning the expanded passages.
func checkDirectHits(ctx context.Context, targets types.SearchTargets, hits []*types.SearchResult) error {
	if !access.KBPolicyPreviewEnabled() || len(hits) == 0 {
		return nil
	}
	rights, err := access.LookupRights(ctx, targets.GetAllKnowledgeBaseIDs())
	if err != nil {
		return err
	}
	for i, hit := range hits {
		if hit == nil || !qaHitInScope(targets, hit) {
			return apperrors.NewForbiddenError("无法访问检索结果")
		}
		hits[i] = scopedImageEvidence(hit)
		if value, managed := rights[hit.KnowledgeBaseID]; managed {
			if value&access.Read == 0 {
				return apperrors.NewForbiddenError("无法访问检索结果")
			}
			if value&access.Download == 0 {
				hits[i] = textReference(hit)
			}
		}
	}
	return nil
}
