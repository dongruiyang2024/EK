package chatpipeline

import (
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestKBPolicyMergedImageScope(t *testing.T) {
	t.Setenv("EK_KB_PERMISSIONS_PREVIEW", "true")
	kept := &types.SearchResult{KnowledgeBaseID: "public", KnowledgeID: "doc"}
	source := &types.SearchResult{KnowledgeBaseID: "other", KnowledgeID: "doc", MatchedImages: []types.MatchedImage{{URL: "image"}}}
	inheritImageEvidence(kept, source)
	require.Empty(t, kept.MatchedImages)
	source.KnowledgeBaseID = "public"
	source.KnowledgeID = "different"
	inheritImageEvidence(kept, source)
	require.Empty(t, kept.MatchedImages)
	source.KnowledgeID = "doc"
	inheritImageEvidence(kept, source)
	require.Len(t, kept.MatchedImages, 1)
}
