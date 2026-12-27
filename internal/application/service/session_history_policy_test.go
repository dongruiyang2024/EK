package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/access"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestKBPolicyHistoryRechecksEverySource(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	rights := searchDocumentPolicy{"prior": access.Ask, "current": access.Ask | access.Read | access.Download}
	ctx := qaPolicyContext(rights)
	cm := &types.ChatManage{}
	cm.History = []*types.History{{SourceKBIDs: []string{"prior"}}}
	cm.MergeResult = []*types.SearchResult{{ID: "ch", KnowledgeBaseID: "current", KnowledgeID: "doc", Content: "private paragraph", KnowledgeTitle: "secret.pdf", ImageInfo: "private original"}}
	original := &types.Message{ID: "m", Role: "assistant", IsCompleted: true, Content: "answer <kb id=\"ch\" title=\"secret.pdf\" /> resource://abc", KnowledgeReferences: cm.MergeResult, RenderedContent: "private prompt"}
	original.ExecutionContext.AnswerKBIDs = answerSources(cm)
	require.ElementsMatch(t, []string{"prior", "current"}, *original.ExecutionContext.AnswerKBIDs)
	dbValue, err := original.ExecutionContext.Value()
	require.NoError(t, err)
	require.NoError(t, original.ExecutionContext.Scan(dbValue))
	other := &types.Message{Role: "assistant", IsCompleted: true, Content: "unverifiable legacy answer"}
	rows := []*types.Message{other, original}
	read := func() []*types.Message {
		got, err := visibleHistory(ctx, rows)
		require.NoError(t, err)
		return got
	}
	got := read()
	require.Len(t, got, 1)
	require.Equal(t, "private original", got[0].KnowledgeReferences[0].ImageInfo)
	rights["current"] = access.Ask | access.Read
	got = read()
	require.True(t, got[0].KnowledgeReferences[0].TextOnly)
	require.Empty(t, got[0].KnowledgeReferences[0].ImageInfo)
	rights["current"] = access.Ask
	got = read()
	data, err := json.Marshal(got)
	require.NoError(t, err)
	require.Contains(t, string(data), "answer")
	for _, marker := range []string{"prior", "current", "secret.pdf", "private", "resource://", "unverifiable"} {
		require.NotContains(t, string(data), marker)
	}
	require.True(t, got[0].KnowledgeReferences[0].Restricted)
	require.Equal(t, "private paragraph", original.KnowledgeReferences[0].Content)
	rights["prior"] = access.Read
	require.Empty(t, read())
	_, err = visibleHistory(context.Background(), rows)
	require.ErrorIs(t, err, access.ErrPolicyUnavailable)
	other.ExecutionContext.AnswerKBIDs = answerSources(&types.ChatManage{})
	require.Equal(t, "unverifiable legacy answer", read()[0].Content)
}

func TestKBPolicyForkAndSharedScope(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	msgs := checkpointedTurn("user", "assistant", "box", "checkpoint", 0)
	ids := []string{"kb"}
	msgs[1].ExecutionContext.AnswerKBIDs = &ids
	msgs[1].IsCompleted = true
	fork, store, _ := newForkFixture(t, nil, msgs)
	rights := searchDocumentPolicy{"kb": access.Read}
	ctx := access.WithDocumentPolicies(searchKnowledgeCtx(), rights)
	_, err := fork.Fork(ctx, 1, "u1", "src", "assistant", "")
	require.ErrorIs(t, err, ErrForkMessageNotFound)
	require.Nil(t, store.created)
	rights["kb"] = access.Ask
	_, err = fork.Fork(ctx, 1, "u1", "src", "assistant", "")
	require.NoError(t, err)
	require.NotNil(t, store.created)
	agent := &types.CustomAgent{TenantID: 100}
	agent.Config.KBSelectionMode = "selected"
	agent.Config.KnowledgeBases = []string{"faq-kb"}
	req := &types.QARequest{CustomAgent: agent, Session: &types.Session{TenantID: 100}, SharedAgentReadOnly: true, KnowledgeBaseIDs: []string{"doc-kb"}}
	s := newTagTargetSessionService()
	_, _, err = s.resolveKnowledgeBases(qaPolicyContext(searchDocumentPolicy{"doc-kb": access.Ask}), req)
	require.ErrorIs(t, err, access.ErrForbidden)
	require.ErrorIs(t, s.AgentQA(ctx, req, nil), access.ErrForbidden)
}
