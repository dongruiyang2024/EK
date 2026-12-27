package ekgateway

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/models/embedding"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

var (
	ErrRestricted = errors.New("当前企业仅开放内置文本模型")
	ErrReplay     = errors.New("该调用已受理，请先核对账单，重新发起将另行计费")
	ErrRate       = errors.New("模型费率或用量上限未配置，请联系管理员")
)

// The identity includes the embedding dimension. A changed model must
// never query an existing index as if it used the same vector space.
func Catalog(ctx context.Context) ([]*types.Model, error) {
	dim, err := strconv.Atoi(os.Getenv("EK_EMBEDDING_DIMENSION"))
	name, vec := strings.TrimSpace(os.Getenv("EK_CHAT_MODEL")), strings.TrimSpace(os.Getenv("EK_EMBEDDING_MODEL"))
	if err != nil || dim < 1 || dim > 65536 || name == "" || vec == "" {
		return nil, ErrCredentials
	}
	tenant, _ := types.TenantIDFromContext(ctx)
	makeModel := func(kind types.ModelType, name, label string, size int) *types.Model {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d", kind, name, size)))
		m := &types.Model{ID: fmt.Sprintf("ek-%x", sum[:16]), TenantID: tenant, Type: kind, Name: name, DisplayName: label, Source: types.ModelSourceRemote, IsBuiltin: true, IsDefault: true, Status: types.ModelStatusActive}
		m.Parameters.EmbeddingParameters.Dimension = size
		return m
	}
	return []*types.Model{makeModel(types.ModelTypeKnowledgeQA, name, "企业问答", 0), makeModel(types.ModelTypeEmbedding, vec, "文档向量", dim)}, nil
}

func Find(ctx context.Context, id string) (*types.Model, error) {
	models, e := Catalog(ctx)
	if e != nil {
		return nil, e
	}
	for _, m := range models {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, ErrRestricted
}

type model struct{ info *types.Model }

func Chat(ctx context.Context, id string) (chat.Chat, error) {
	m, e := Find(ctx, id)
	if e != nil {
		return nil, e
	}
	if m.Type != types.ModelTypeKnowledgeQA {
		return nil, ErrRestricted
	}
	return model{m}, nil
}
func Embedding(ctx context.Context, id string) (embedding.Embedder, error) {
	m, e := Find(ctx, id)
	if e != nil {
		return nil, e
	}
	if m.Type != types.ModelTypeEmbedding {
		return nil, ErrRestricted
	}
	return model{m}, nil
}
func (m model) GetModelName() string { return m.info.Name }
func (m model) GetModelID() string   { return m.info.ID }
func (m model) GetDimensions() int   { return m.info.Parameters.EmbeddingParameters.Dimension }

func request(ctx context.Context, path, purpose string, batch int, payload any) (io.ReadCloser, error) {
	base, token, e := Connection()
	if e != nil {
		return nil, e
	}
	space, ok := types.TenantIDFromContext(ctx)
	if !ok || space == 0 || purpose == "" {
		return nil, ErrRestricted
	}
	actor, _ := types.UserIDFromContext(ctx)
	if actor == "" {
		actor = "system"
	}
	op, _ := types.RequestIDFromContext(ctx)
	if op == "" {
		op = uuid.NewString()
	}
	callID := uuid.NewString()
	if job := types.EKOperationFromContext(ctx); job != nil {
		if job.ID == "" || job.Actor == "" || job.Step == "" {
			return nil, ErrRestricted
		}
		op, actor = job.ID, job.Actor
		callID = fmt.Sprintf("%s.%s.%s.%d", op, job.Step, purpose, batch)
	} else if purpose == "index" || purpose == "document_summary" || purpose == "question_generation" || purpose == "document_auto_tag" {
		// A task queued before the metering migration has no idempotency identity.
		return nil, ErrRestricted
	}
	raw, e := json.Marshal(payload)
	if e != nil {
		return nil, ErrRestricted
	}
	req, e := http.NewRequestWithContext(ctx, "POST", base+"/api/v1/ek/"+path, bytes.NewReader(raw))
	if e != nil {
		return nil, ErrCredentials
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-EK-Space", strconv.FormatUint(space, 10))
	req.Header.Set("X-EK-Actor", actor)
	req.Header.Set("X-EK-Operation", op)
	req.Header.Set("X-EK-Call", callID)
	req.Header.Set("X-EK-Purpose", purpose)
	// Do not pass this request through the generic provider retry chain.
	client := http.Client{Timeout: 5 * time.Minute, CheckRedirect: NoRedirect}
	res, e := client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrUnavailable
	}
	if res.StatusCode == 200 {
		return res.Body, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, ErrCredentials
	case 402:
		return nil, ErrInsufficient
	case 409:
		return nil, ErrReplay
	case 422:
		return nil, ErrRate
	default:
		return nil, ErrUnavailable
	}
}

func (m model) send(ctx context.Context, messages []chat.Message, opts *chat.ChatOptions, stream bool) (io.ReadCloser, error) {
	purpose, _ := types.LLMCallMetadataFromContext(ctx)
	switch purpose {
	case "knowledge_qa", "query_rewrite", "session_title", "document_summary", "document_auto_tag", "question_generation":
	default:
		return nil, ErrRestricted
	}
	if len(messages) == 0 || opts != nil && len(opts.Tools) > 0 {
		return nil, ErrRestricted
	}
	items := make([]map[string]string, 0, len(messages))
	for _, msg := range messages {
		if (msg.Role != "system" && msg.Role != "assistant" && msg.Role != "user") || len(msg.MultiContent)+len(msg.ToolCalls)+len(msg.Images) > 0 {
			return nil, ErrRestricted
		}
		items = append(items, map[string]string{"role": msg.Role, "content": msg.Content})
	}
	budget := opts.CompletionBudget()
	if budget <= 0 {
		budget = 2048
	}
	body := map[string]any{"messages": items, "model": m.info.Name, "stream": stream, "max_tokens": budget}
	if opts != nil {
		body["temperature"] = opts.Temperature
		if opts.TopP > 0 {
			body["top_p"] = opts.TopP
		}
	}
	return request(ctx, "chat/completions", purpose, 0, body)
}

type completion struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Reason string `json:"finish_reason"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}

func (m model) Chat(ctx context.Context, msg []chat.Message, opts *chat.ChatOptions) (*types.ChatResponse, error) {
	body, e := m.send(ctx, msg, opts, false)
	if e != nil {
		return nil, e
	}
	defer body.Close()
	var res completion
	if json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&res) != nil || len(res.Choices) != 1 || res.Choices[0].Message.Content == "" {
		return nil, ErrUnavailable
	}
	return &types.ChatResponse{Content: res.Choices[0].Message.Content, FinishReason: res.Choices[0].Reason}, nil
}

func (m model) ChatStream(ctx context.Context, msg []chat.Message, opts *chat.ChatOptions) (<-chan types.StreamResponse, error) {
	body, e := m.send(ctx, msg, opts, true)
	if e != nil {
		return nil, e
	}
	ch := make(chan types.StreamResponse)
	go func() {
		defer close(ch)
		defer body.Close()
		emit := func(item types.StreamResponse) bool {
			select {
			case <-ctx.Done():
				return false
			case ch <- item:
				return true
			}
		}
		scan := bufio.NewScanner(body)
		scan.Buffer(nil, 2<<20)
		reason := ""
		sent := false
		for scan.Scan() {
			data, ok := strings.CutPrefix(scan.Text(), "data:")
			if !ok {
				continue
			}
			data = strings.TrimSpace(data)
			if data == "[DONE]" && sent {
				emit(types.StreamResponse{ResponseType: types.ResponseTypeAnswer, Done: true, FinishReason: reason})
				return
			}
			var part completion
			if json.Unmarshal([]byte(data), &part) != nil || len(part.Error) > 0 {
				break
			}
			if len(part.Choices) == 0 {
				continue
			}
			choice := part.Choices[0]
			if choice.Reason != "" {
				reason = choice.Reason
			}
			if choice.Delta.Content != "" {
				if !emit(types.StreamResponse{ResponseType: types.ResponseTypeAnswer, Content: choice.Delta.Content}) {
					return
				}
				sent = true
			}
		}
		emit(types.StreamResponse{ResponseType: types.ResponseTypeError, Content: ErrUnavailable.Error(), Done: true})
	}()
	return ch, nil
}

func (m model) Embed(ctx context.Context, text string) ([]float32, error) {
	vectors, e := m.BatchEmbed(ctx, []string{text})
	if e != nil {
		return nil, e
	}
	return vectors[0], nil
}
func (m model) BatchEmbedWithPool(ctx context.Context, _ embedding.Embedder, texts []string) ([][]float32, error) {
	return m.BatchEmbed(ctx, texts)
}
func (m model) BatchEmbed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if types.IsEmbedQuery(ctx) {
		return m.vectors(ctx, "query_embedding", 0, texts)
	}
	// Limit the reservation to 16 texts at a time. Stop at the first failure;
	// a partial vector set cannot make a document searchable.
	const batchSize = 16
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += batchSize {
		vectors, e := m.vectors(ctx, "index", i/batchSize, texts[i:min(len(texts), i+batchSize)])
		if e != nil {
			return nil, e
		}
		out = append(out, vectors...)
	}
	return out, nil
}
func (m model) vectors(ctx context.Context, purpose string, batch int, texts []string) ([][]float32, error) {
	body, e := request(ctx, "embeddings", purpose, batch, map[string]any{"input": texts, "model": m.info.Name, "encoding_format": "float"})
	if e != nil {
		return nil, e
	}
	defer body.Close()
	var response struct {
		Data []struct {
			Index  int       `json:"index"`
			Vector []float32 `json:"embedding"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(body, 64<<20)).Decode(&response) != nil || len(response.Data) != len(texts) {
		return nil, ErrUnavailable
	}
	out := make([][]float32, len(texts))
	for _, item := range response.Data {
		if item.Index < 0 || item.Index >= len(out) || out[item.Index] != nil || len(item.Vector) != m.GetDimensions() {
			return nil, ErrUnavailable
		}
		out[item.Index] = item.Vector
	}
	return out, nil
}
