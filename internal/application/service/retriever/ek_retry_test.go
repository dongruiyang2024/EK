package retriever

import (
	"context"
	"errors"
	"github.com/Tencent/WeKnora/internal/models/embedding"
	"testing"
)

type failedBatch struct {
	embedding.Embedder
	calls int
}

func (f *failedBatch) BatchEmbedWithPool(context.Context, embedding.Embedder, []string) ([][]float32, error) {
	f.calls++
	return nil, errors.New("insufficient funds")
}
func TestEKNoBatchRetry(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	f := new(failedBatch)
	if _, e := batchEmbedWithBackoff(context.Background(), f, []string{"text"}); e == nil || f.calls != 1 {
		t.Fatal(e, f.calls)
	}
}
