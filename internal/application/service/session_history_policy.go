package service

import (
	"context"
	"regexp"
	"slices"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
)

// The server records the sources that reached generation, including previous
// answers used as context. A verified empty set is distinct from an old row.
func answerSources(cm *types.ChatManage) *[]string {
	if !access.KBPolicyPreviewEnabled() {
		return nil
	}
	ids := make([]string, 0)
	for _, h := range cm.History {
		ids = append(ids, h.SourceKBIDs...)
	}
	for _, hit := range cm.MergeResult {
		if hit != nil && hit.KnowledgeBaseID != "" {
			ids = append(ids, hit.KnowledgeBaseID)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	return &ids
}

var historyKBTag = regexp.MustCompile(`(?is)<(?:kb|ref)\b[^>]*>`)

// History, follow-ups and forks must consume the same projection. Never
// modify the stored message while projecting it for the current reader.
func visibleHistory(ctx context.Context, rows []*types.Message) ([]*types.Message, error) {
	if !access.KBPolicyPreviewEnabled() {
		return rows, nil
	}
	var ids []string
	for _, m := range rows {
		if m != nil && m.ExecutionContext.AnswerKBIDs != nil {
			ids = append(ids, (*m.ExecutionContext.AnswerKBIDs)...)
		}
	}
	rights, err := access.LookupRights(ctx, uniqueNonEmptyStrings(ids))
	if err != nil {
		return nil, err
	}
	page := ctx.Value(types.HistoryPageContextKey) == true
	out := make([]*types.Message, 0, len(rows))
	for _, m := range rows {
		if m == nil {
			continue
		}
		view := *m
		view.RenderedContent = ""
		view.AgentSteps = nil
		view.UsedMemories = nil
		view.MentionedItems = nil
		view.Artifacts = nil
		view.SandboxCheckpoint = nil
		if m.Role == "user" {
			view.KnowledgeReferences = nil
			out = append(out, &view)
			continue
		}
		sources := m.ExecutionContext.AnswerKBIDs
		allowed, stripLinks := m.Role == "assistant" && sources != nil && m.IsCompleted, false
		if allowed {
			for _, id := range *sources {
				if id == "" || rights[id]&access.Ask == 0 {
					allowed = false
					break
				}
				if rights[id]&access.Download == 0 {
					stripLinks = true
				}
			}
		}
		if !allowed {
			// Keep the cursor and page length without copying any answer fields.
			// Follow-up prompts, single reads and forks still omit the row entirely.
			if page {
				out = append(out, &types.Message{ID: m.ID, CreatedAt: m.CreatedAt, Role: "assistant", IsCompleted: true, HistoryRestricted: true})
			}
			continue
		}
		view.KnowledgeReferences = make(types.References, 0, len(m.KnowledgeReferences))
		for i, ref := range m.KnowledgeReferences {
			if ref == nil {
				continue
			}
			id := ref.KnowledgeBaseID
			switch {
			case ref.Restricted:
				view.KnowledgeReferences = append(view.KnowledgeReferences, &types.SearchResult{Restricted: true, Seq: ref.Seq})
			case id == "" && ref.ChunkType == string(types.ChunkTypeWebSearch) && ref.KnowledgeSource == "web_search":
				view.KnowledgeReferences = append(view.KnowledgeReferences, ref)
			case !slices.Contains(*sources, id) || rights[id]&access.Read == 0:
				view.KnowledgeReferences = append(view.KnowledgeReferences, &types.SearchResult{Restricted: true, Seq: i + 1})
				stripLinks = true
			case rights[id]&access.Download == 0:
				view.KnowledgeReferences = append(view.KnowledgeReferences, textReference(ref))
			default:
				view.KnowledgeReferences = append(view.KnowledgeReferences, scopedImageEvidence(ref))
			}
		}
		if stripLinks {
			view.Content = qaResourceURL.ReplaceAllString(historyKBTag.ReplaceAllString(view.Content, ""), "")
			view.Images = nil
			view.Attachments = nil
		}
		out = append(out, &view)
	}
	return out, nil
}
