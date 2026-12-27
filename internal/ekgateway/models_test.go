package ekgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setup(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("EK_STANDARD", "true")
	t.Setenv("EK_DEPLOYMENT_TOKEN", "ek_"+strings.Repeat("b", 64))
	t.Setenv("EK_CHAT_MODEL", "chat")
	t.Setenv("EK_EMBEDDING_MODEL", "vec")
	t.Setenv("EK_EMBEDDING_DIMENSION", "2")
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = context.WithValue(ctx, types.UserIDContextKey, "user-1")
	ctx = context.WithValue(ctx, types.RequestIDContextKey, "turn-1")
	return types.WithLLMCallMetadata(ctx, "knowledge_qa", "")
}
func TestEKManagedQA(t *testing.T) {
	ctx := setup(t)
	calls := map[string]bool{}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-EK-Call")
		if id == "" || calls[id] || r.Header.Get("X-EK-Operation") != "turn-1" || r.Header.Get("X-EK-Actor") != "user-1" || r.Header.Get("X-EK-Space") != "7" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ek_") {
			t.Error("invalid identity")
		}
		calls[id] = true
		if r.URL.Path == "/api/v1/ek/embeddings" && r.Header.Get("X-EK-Purpose") == "query_embedding" {
			fmt.Fprint(w, `{"data":[{"index":0,"embedding":[1,2]}]}`)
			return
		}
		if r.URL.Path != "/api/v1/ek/chat/completions" || r.Header.Get("X-EK-Purpose") != "knowledge_qa" {
			t.Error(r.URL.Path)
		}
		var in struct {
			Max    int  `json:"max_tokens"`
			Stream bool `json:"stream"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Max != 40 {
			t.Error(in)
		}
		if !in.Stream {
			fmt.Fprint(w, `{"choices":[{"message":{"content":"各填一张"}}]}`)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"各填一张\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer gateway.Close()
	t.Setenv("EK_GATEWAY_URL", gateway.URL)
	catalog, e := Catalog(ctx)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(catalog)
	if strings.Contains(string(raw), gateway.URL) || strings.Contains(string(raw), "ek_bbb") {
		t.Fatal("credential disclosure")
	}
	if _, e = Find(ctx, "legacy"); !errors.Is(e, ErrRestricted) {
		t.Fatal(e)
	}
	vec, _ := Embedding(ctx, catalog[1].ID)
	out, e := vec.Embed(types.WithEmbedQuery(ctx), "同型号合单？")
	if e != nil || len(out) != 2 {
		t.Fatal(out, e)
	}
	model, _ := Chat(ctx, catalog[0].ID)
	messages := []chat.Message{{Role: "user", Content: "同型号合单？"}}
	opts := &chat.ChatOptions{MaxCompletionTokens: 40}
	resp, e := model.Chat(ctx, messages, opts)
	if e != nil || resp.Content != "各填一张" {
		t.Fatal(e)
	}
	ch, e := model.ChatStream(ctx, messages, opts)
	if e != nil {
		t.Fatal(e)
	}
	first, last := <-ch, <-ch
	if first.Content != "各填一张" || !last.Done || len(calls) != 3 {
		t.Fatal(first, last, calls)
	}
	t.Setenv("EK_EMBEDDING_DIMENSION", "3")
	if _, e = Embedding(ctx, catalog[1].ID); !errors.Is(e, ErrRestricted) {
		t.Fatal("stale dimension accepted")
	}
}
func TestEKFailures(t *testing.T) {
	ctx := setup(t)
	for status, want := range map[int]error{401: ErrCredentials, 402: ErrInsufficient, 409: ErrReplay, 422: ErrRate, 503: ErrUnavailable, 307: ErrUnavailable} {
		calls := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Location", "/other")
			http.Error(w, "private response", status)
		}))
		t.Setenv("EK_GATEWAY_URL", server.URL)
		_, e := request(ctx, "embeddings", "query_embedding", 0, nil)
		server.Close()
		if !errors.Is(e, want) || PublicError(fmt.Errorf("nested: %w", e)) != want.Error() || calls != 1 {
			t.Fatal(status, e, calls)
		}
		if _, e = request(ctx, "embeddings", "query_embedding", 0, nil); !errors.Is(e, ErrUnavailable) {
			t.Fatal(e)
		}
	}
	if PublicError(errors.New("private transport details")) != "" {
		t.Fatal("private error exposed")
	}
	t.Setenv("EK_GATEWAY_URL", "http://example.invalid")
	if _, _, e := Connection(); !errors.Is(e, ErrCredentials) {
		t.Fatal(e)
	}
}

func TestEKDocumentRetry(t *testing.T) {
	ctx := setup(t)
	job := types.NewEKOperation(ctx)
	// Serialize the same payload twice, as happens on queue redelivery.
	raw, e := json.Marshal(types.DocumentProcessPayload{EKOperation: job})
	if e != nil {
		t.Fatal(e)
	}
	catalog, _ := Catalog(ctx)
	vec, _ := Embedding(ctx, catalog[1].ID)
	docs := make([]string, 34)
	for i := range docs {
		docs[i] = fmt.Sprintf("段落%d", i)
	}
	charged := map[string]bool{}
	attempts := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-EK-Call")
		attempts = append(attempts, id)
		if r.Header.Get("X-EK-Actor") != "user-1" || r.Header.Get("X-EK-Operation") != job.ID {
			t.Error("lost initiator or operation")
		}
		if charged[id] {
			w.WriteHeader(409)
			return
		}
		if r.Header.Get("X-EK-Purpose") == "document_summary" {
			w.WriteHeader(402)
			return
		}
		if r.Header.Get("X-EK-Purpose") != "index" {
			t.Error("purpose")
		}
		if len(charged) > 0 {
			w.WriteHeader(402)
			return
		}
		var request struct {
			Input []string `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Input) != 16 {
			t.Error("batch")
		}
		charged[id] = true
		data := []map[string]any{}
		for i := range request.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1, 2}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer server.Close()
	t.Setenv("EK_GATEWAY_URL", server.URL)
	worker := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	for _, want := range []error{ErrInsufficient, ErrReplay} {
		var payload types.DocumentProcessPayload
		if e = json.Unmarshal(raw, &payload); e != nil {
			t.Fatal(e)
		}
		out, e := vec.BatchEmbedWithPool(types.WithEKOperation(worker, payload.EKOperation, "document"), vec, docs)
		if !errors.Is(e, want) || out != nil {
			t.Fatal(out, e)
		}
	}
	if len(attempts) != 3 || attempts[0] != attempts[2] || attempts[0] == attempts[1] || len(charged) != 1 {
		t.Fatal(attempts)
	}
	model, _ := Chat(ctx, catalog[0].ID)
	_, e = model.Chat(types.WithLLMCallMetadata(types.WithEKOperation(worker, job, "summary"), "document_summary", ""), []chat.Message{{Role: "user", Content: "摘要"}}, nil)
	if !errors.Is(e, ErrInsufficient) || len(attempts) != 4 || len(charged) != 1 {
		t.Fatal(e, attempts)
	}
	if _, e = vec.BatchEmbed(worker, docs); !errors.Is(e, ErrRestricted) {
		t.Fatal("unidentified task billed")
	}
	if types.NewEKOperation(ctx).ID == job.ID {
		t.Fatal("new operation was not distinguished")
	}
}

func TestEKFAQOperationSurvivesQueue(t *testing.T) {
	ctx := setup(t)
	op := types.NewEKOperation(ctx)
	var faq types.FAQImportPayload
	var clone types.KBClonePayload
	for _, payload := range []any{types.FAQImportPayload{EKOperation: op}, types.KBClonePayload{EKOperation: op}} {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &faq); err != nil || faq.EKOperation == nil || *faq.EKOperation != *op {
			t.Fatal("lost FAQ billing identity", err)
		}
		if err = json.Unmarshal(raw, &clone); err != nil || clone.EKOperation == nil || *clone.EKOperation != *op {
			t.Fatal("lost clone billing identity", err)
		}
	}
}
