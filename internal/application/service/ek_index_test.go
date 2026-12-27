package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/embedding"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
)

type ekEditKB struct {
	interfaces.KnowledgeBaseRepository
}

func (ekEditKB) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return &types.KnowledgeBase{IndexingStrategy: types.IndexingStrategy{VectorEnabled: true}}, nil
}

type ekEditModel struct {
	interfaces.ModelService
	op *types.EKOperation
}

func (m *ekEditModel) GetEmbeddingModel(ctx context.Context, _ string) (embedding.Embedder, error) {
	m.op = types.EKOperationFromContext(ctx)
	return nil, errors.New("model unavailable")
}
func TestEKChunkEditsHaveIndependentOperationIDs(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	m := &ekEditModel{}
	s := chunkService{kbRepository: ekEditKB{}, modelService: m}
	ctx := context.WithValue(context.Background(), types.UserIDContextKey, "editor")
	var last string
	for range 2 {
		require.Error(t, s.syncChunkIndex(ctx, &types.Chunk{ID: "a"}))
		require.NotNil(t, m.op)
		require.Equal(t, "editor", m.op.Actor)
		require.Equal(t, "chunk", m.op.Step)
		require.NotEqual(t, last, m.op.ID)
		last = m.op.ID
	}
}

func TestEKLegacyFAQImportStopsBeforeWrites(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	err := (&knowledgeService{}).ProcessFAQImport(context.Background(), asynq.NewTask(types.TypeFAQImport, []byte(`{"task_id":"old"}`)))
	require.ErrorIs(t, err, asynq.SkipRetry)
}
