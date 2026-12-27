package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/application/access"
	chatpipeline "github.com/Tencent/WeKnora/internal/application/service/chat_pipeline"
	"github.com/Tencent/WeKnora/internal/config"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/models/rerank"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func qaPolicyContext(rights searchDocumentPolicy) context.Context {
	ctx := types.WithCaller(tagTargetContext(), types.Caller{TenantID: 100, UserID: "member", Role: types.TenantRoleViewer})
	return access.WithDocumentPolicies(ctx, rights)
}

type qaTestKBs struct {
	*tagTargetKnowledgeBaseService
	searched   []string
	unexpected bool
}

func (s *qaTestKBs) ResolveEmbeddingModelKeys(context.Context, []*types.KnowledgeBase) map[string]string {
	return nil
}
func (s *qaTestKBs) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return []*types.KnowledgeBase{s.kbs["doc-kb"], s.kbs["faq-kb"]}, nil
}

func (s *qaTestKBs) HybridSearch(ctx context.Context, id string, params types.SearchParams) ([]*types.SearchResult, error) {
	s.searched = append(s.searched, params.KnowledgeBaseIDs...)
	var results []*types.SearchResult
	for _, kbID := range params.KnowledgeBaseIDs {
		if err := access.AuthorizeKBAccess(ctx, nil, []*types.KnowledgeBase{s.kbs[kbID]}); err != nil {
			return nil, err
		}
		body := "ALLOWED_FACT resource://bucket/original.pdf"
		if kbID == "faq-kb" {
			body = "SUPERVISOR_SECRET"
		}
		results = append(results, &types.SearchResult{
			ID: "private-chunk", KnowledgeID: "private-doc", KnowledgeBaseID: kbID,
			KnowledgeTitle: "internal.pdf", KnowledgeFilename: "internal.pdf",
			Content: body, Score: 1, Metadata: map[string]string{"url": "file://sensitive"},
		})
	}
	if s.unexpected {
		results = append(results, &types.SearchResult{KnowledgeBaseID: "faq-kb", ID: "bad", Content: "SUPERVISOR_SECRET"})
	}
	return results, nil
}

type qaCaptureModel struct {
	captureChatModel
	rewrite []chat.Message
	ranked  []string
}

func (m *qaCaptureModel) Chat(_ context.Context, messages []chat.Message, _ *chat.ChatOptions) (*types.ChatResponse, error) {
	m.rewrite = messages
	return &types.ChatResponse{Content: `{"intent":"kb_search","rewrite_query":"返修期限"}`}, nil
}

func (m *qaCaptureModel) Rerank(ctx context.Context, query string, docs []string) ([]rerank.RankResult, error) {
	m.ranked = docs
	return (&scoredReranker{scores: []float64{0.99}}).Rerank(ctx, query, docs)
}

func TestKBPolicyQAModelAndReferences(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	for _, tc := range []struct {
		name       string
		rights     access.KBRight
		unexpected bool
	}{
		{"ask", access.Ask, false},
		{"read", access.Read, false},
		{"both", access.Ask | access.Read, false},
		{"outside-target", access.Ask, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTagTargetSessionService()
			kbs := &qaTestKBs{tagTargetKnowledgeBaseService: s.knowledgeBaseService.(*tagTargetKnowledgeBaseService), unexpected: tc.unexpected}
			s.knowledgeBaseService = kbs
			ctx := qaPolicyContext(searchDocumentPolicy{"doc-kb": tc.rights, "faq-kb": access.Read})
			model := &qaCaptureModel{}
			models := newRerankModelService()
			models.chatModel, models.reranker = model, model
			s.modelService = models
			s.eventManager = chatpipeline.NewEventManager()
			chatpipeline.NewPluginSearchParallel(s.eventManager, kbs, s.knowledgeService, nil, s.cfg, nil, nil, nil, nil, nil, nil, nil, nil)
			chatpipeline.NewPluginQueryUnderstand(s.eventManager, s.modelService, nil, nil, s.cfg)
			chatpipeline.NewPluginRerank(s.eventManager, s.modelService, nil)
			chatpipeline.NewPluginMerge(s.eventManager, nil, nil)
			chatpipeline.NewPluginIntoChatMessage(s.eventManager, nil, nil)
			chatpipeline.NewPluginChatCompletionStream(s.eventManager, s.modelService)
			bus := event.NewEventBus()
			var refs types.References
			bus.On(event.EventAgentReferences, func(ctx context.Context, evt event.Event) error {
				refs = evt.Data.(event.AgentReferencesData).References.([]*types.SearchResult)
				return nil
			})
			var tools int
			bus.On(event.EventAgentToolCall, func(context.Context, event.Event) error { tools++; return nil })
			req := &types.QARequest{
				Session: &types.Session{ID: "qa-session", TenantID: 100}, TurnLeaseHeld: true,
				Query: "返修期限是多久？", SummaryModelID: "qa", KnowledgeBaseIDs: []string{"doc-kb"},
			}
			req.CustomAgent = &types.CustomAgent{TenantID: 100}
			req.CustomAgent.Config.ModelID = "chat-1"
			req.CustomAgent.Config.RerankModelID = "rr-1"
			req.CustomAgent.Config.EnableRewrite = true
			req.CustomAgent.Config.KBSelectionMode = "all"
			s.cfg.Conversation = &config.ConversationConfig{RewritePromptUser: "{{query}}", Summary: &config.SummaryConfig{ContextTemplate: "{{query}}\n{{contexts}}"}}
			_, directErr := s.buildSearchTargets(ctx, 100, req.KnowledgeBaseIDs, nil, nil)
			if tc.rights&access.Read == 0 {
				require.Error(t, directErr)
			} else {
				require.NoError(t, directErr)
			}
			if tc.rights&access.Ask != 0 {
				// Automatic selection must exclude the read-only supervisor KB.
				req.KnowledgeBaseIDs = nil
			}
			err := s.KnowledgeQA(ctx, req, bus)
			if tc.rights&access.Ask == 0 || tc.unexpected {
				require.Error(t, err)
				require.Empty(t, model.lastMessages)
				require.Empty(t, model.ranked)
				if tc.rights&access.Ask == 0 {
					require.Empty(t, model.rewrite)
				}
				require.Empty(t, refs)
				if !tc.unexpected {
					require.Empty(t, kbs.searched)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{"doc-kb"}, kbs.searched)
			require.NotEmpty(t, model.rewrite)
			require.NotEmpty(t, model.ranked)
			rewrite, err := json.Marshal(model.rewrite)
			require.NoError(t, err)
			require.NotContains(t, string(rewrite), "SUPERVISOR_SECRET")
			for _, doc := range model.ranked {
				require.NotContains(t, doc, "SUPERVISOR_SECRET")
			}
			input, err := json.Marshal(model.lastMessages)
			require.NoError(t, err)
			require.Contains(t, string(input), "ALLOWED_FACT")
			require.NotContains(t, string(input), "SUPERVISOR_SECRET")
			require.NotContains(t, string(input), "original.pdf")
			require.Len(t, refs, 1)
			encoded, err := json.Marshal(refs)
			require.NoError(t, err)
			if tc.rights&access.Read == 0 {
				require.Zero(t, tools)
				require.NotContains(t, string(input), "internal.pdf")
				require.NotContains(t, string(input), "private-doc")
				require.Contains(t, string(input), "来源 [1]")
				require.JSONEq(t, `[{"restricted":true,"seq":1}]`, string(encoded))
				require.Equal(t, &types.SearchResult{Seq: 1, Restricted: true}, refs[0])
			} else {
				require.True(t, refs[0].TextOnly)
				require.NotContains(t, string(encoded), "sensitive")
				require.NotContains(t, string(encoded), "original.pdf")
				require.Contains(t, string(encoded), "internal.pdf")
				require.Contains(t, string(encoded), "ALLOWED_FACT")
			}
		})
	}
}

func TestKBPolicyQASelectionAndRevocation(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	s := newTagTargetSessionService()
	s.knowledgeBaseService = &qaTestKBs{tagTargetKnowledgeBaseService: s.knowledgeBaseService.(*tagTargetKnowledgeBaseService)}
	rights := searchDocumentPolicy{"doc-kb": access.Ask, "faq-kb": access.Read}
	ctx := qaPolicyContext(rights)
	agent := &types.CustomAgent{TenantID: 100}
	agent.Config.KBSelectionMode = "all"
	req := &types.QARequest{Session: &types.Session{TenantID: 100}, CustomAgent: agent}
	ids, _, err := s.resolveKnowledgeBases(ctx, req)
	require.NoError(t, err)
	require.Equal(t, []string{"doc-kb"}, ids)
	req.KnowledgeBaseIDs = []string{"doc-kb", "faq-kb"}
	_, _, err = s.resolveKnowledgeBases(ctx, req)
	require.Error(t, err)
	req.KnowledgeBaseIDs = nil
	req.TagScopes = []types.TagScope{{KnowledgeBaseID: "doc-kb", TagIDs: []string{"tag-a"}}}
	_, _, err = s.resolveKnowledgeBases(ctx, req)
	require.Error(t, err)
	req.TagScopes = nil
	_, err = s.buildSearchTargets(ctx, 100, nil, []string{"missing"}, nil)
	require.Error(t, err)
	qaCtx := access.WithQASearch(ctx, ids)
	check := access.NewKBPermissions(qaCtx, nil)
	allowed, err := check.Check("doc-kb", 100, types.OrgRoleViewer)
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = check.CheckSearch("doc-kb", 100)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = check.CheckSearch("faq-kb", 100)
	require.NoError(t, err)
	require.False(t, allowed)
	cm := &types.ChatManage{}
	cm.SearchTargets = types.SearchTargets{{Type: types.SearchTargetTypeKnowledgeBase, KnowledgeBaseID: "doc-kb", TenantID: 100}}
	cm.MergeResult = []*types.SearchResult{{KnowledgeBaseID: "doc-kb", KnowledgeID: "doc-1", Content: "ALLOWED_FACT"}}
	_, err = checkQAStage(tagTargetContext(), cm, types.QUERY_UNDERSTAND)
	require.ErrorIs(t, err, access.ErrPolicyUnavailable)
	rights["doc-kb"] = access.Ask | access.Read
	cm.MergeResult[0].CitationSources = []*types.SearchResult{{KnowledgeBaseID: "faq-kb", Content: "SUPERVISOR_SECRET"}}
	_, err = checkQAStage(ctx, cm, types.INTO_CHAT_MESSAGE)
	require.Error(t, err)
	cm.MergeResult[0].CitationSources = nil
	_, err = checkQAStage(ctx, cm, types.INTO_CHAT_MESSAGE)
	require.NoError(t, err)
	rights["doc-kb"] = access.Ask
	_, err = checkQAStage(ctx, cm, types.CHAT_COMPLETION_STREAM)
	require.Error(t, err)
	cm.SearchTargets[0].Type = types.SearchTargetTypeKnowledge
	cm.SearchTargets[0].KnowledgeIDs = []string{"doc-1"}
	_, err = checkQAStage(ctx, cm, types.QUERY_UNDERSTAND)
	require.Error(t, err)
	rights["doc-kb"] = 0
	_, err = checkQAStage(ctx, cm, types.CHAT_COMPLETION_STREAM)
	require.Error(t, err)
	ids, _, err = s.resolveKnowledgeBases(ctx, req)
	require.NoError(t, err)
	require.Empty(t, ids)
	require.False(t, types.HasKnowledgeRetrievalScope(nil, ids, nil))
}

func TestKBPolicyQADirectSearch(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	rights := searchDocumentPolicy{"kb-1": access.Ask}
	ctx := access.WithDocumentPolicies(searchKnowledgeCtx(), rights)
	hit := &types.SearchResult{ID: "one", KnowledgeBaseID: "kb-1", KnowledgeID: "k1", Content: "parsed text", Metadata: map[string]string{"url": "resource://private"}}
	retrieval := &fakeRetrieval{results: []*types.SearchResult{hit}}
	models := newRerankModelService()
	models.reranker = &scoredReranker{scores: []float64{0.98}}
	s := newSearchKnowledgeService(t, nil, models, retrieval)
	search := func() (*types.RetrievalResult, error) {
		return s.SearchKnowledge(ctx, []string{"kb-1"}, nil, nil, "返修期限是多久？", nil)
	}
	_, err := search()
	require.Error(t, err)
	require.Empty(t, retrieval.seen.SearchTargets)
	rights["kb-1"] = access.Read
	got, err := search()
	require.NoError(t, err)
	require.Len(t, got.Results, 1)
	require.Equal(t, "parsed text", got.Results[0].Content)
	require.True(t, got.Results[0].TextOnly)
	require.Empty(t, got.Results[0].Metadata)
	retrieval.results = []*types.SearchResult{{KnowledgeBaseID: "unselected", Content: "SUPERVISOR_SECRET"}}
	_, err = search()
	require.Error(t, err)
}
