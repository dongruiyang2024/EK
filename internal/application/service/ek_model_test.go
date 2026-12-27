package service

import (
	"context"
	"github.com/Tencent/WeKnora/internal/types"
	"testing"
)

func TestEKModelService(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	t.Setenv("EK_CHAT_MODEL", "chat")
	t.Setenv("EK_EMBEDDING_MODEL", "vec")
	t.Setenv("EK_EMBEDDING_DIMENSION", "3")
	ctx := context.Background()
	// No repository or provider configured. Even a pre-existing row must be unreachable.
	s := &modelService{}
	catalog, err := s.ListModels(ctx)
	if err != nil || len(catalog) != 2 {
		t.Fatal(catalog, err)
	}
	if _, err = s.GetChatModel(ctx, catalog[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetChatModel(ctx, "old"); err == nil {
		t.Fatal("legacy chat")
	}
	if _, err = s.GetEmbeddingModelForTenant(ctx, "old", 9); err == nil {
		t.Fatal("legacy embedding")
	}
	if err = s.CreateModel(ctx, &types.Model{}); err == nil {
		t.Fatal("write allowed")
	}
	if _, err = s.GetASRModel(ctx, "old"); err == nil {
		t.Fatal("speech allowed")
	}
	if _, err = s.GetVLMModel(ctx, "old"); err == nil {
		t.Fatal("image allowed")
	}
	if _, err = s.GetRerankModel(ctx, "old"); err == nil {
		t.Fatal("rerank allowed")
	}
}

func TestEKOptionalSummaryFailurePreservesIndex(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	doc := &types.Knowledge{ParseStatus: types.ParseStatusCompleted, SummaryStatus: types.SummaryStatusProcessing}
	applyRetryableSummaryFailureState(doc, []*types.Chunk{{Content: "第 3 条 不同订单须分单提交。"}}, false)
	if doc.ParseStatus != types.ParseStatusCompleted || doc.SummaryStatus != types.SummaryStatusFailed {
		t.Fatal(doc.ParseStatus, doc.SummaryStatus)
	}
}
