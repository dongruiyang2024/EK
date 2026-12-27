// Package ekgateway connects the customer backend to its own managed account.
// Deployment credentials never come from request data or the model catalog.
package ekgateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	ErrCredentials  = errors.New("企业模型服务凭据无效，请联系管理员")
	ErrUnavailable  = errors.New("企业模型服务暂时无法连接")
	ErrInsufficient = errors.New("企业余额不足，请联系管理员充值")
)

func Connection() (string, string, error) {
	base := strings.TrimRight(os.Getenv("EK_GATEWAY_URL"), "/")
	token := os.Getenv("EK_DEPLOYMENT_TOKEN")
	u, e := url.Parse(base)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) ||
		!strings.HasPrefix(token, "ek_") || len(token) != 67 {
		return "", "", ErrCredentials
	}
	return base, token, nil
}

func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func Account(ctx context.Context, calls bool, query url.Values) (json.RawMessage, error) {
	base, token, e := Connection()
	if e != nil {
		return nil, e
	}
	allowed := url.Values{}
	path := "/api/v1/ek/account"
	if calls {
		path = "/api/v1/ek/calls"
		for _, key := range []string{"from", "to", "space", "initiator", "purpose", "operation_id"} {
			if value := query.Get(key); value != "" {
				allowed.Set(key, value)
			}
		}
	}
	for _, key := range []string{"before"} {
		if value := query.Get(key); value != "" {
			allowed.Set(key, value)
		}
	}
	req, e := http.NewRequestWithContext(ctx, "GET", base+path+"?"+allowed.Encode(), nil)
	if e != nil {
		return nil, ErrCredentials
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: NoRedirect}
	res, e := client.Do(req)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, ErrCredentials
	}
	var result struct {
		Data json.RawMessage `json:"data"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&result) != nil || len(result.Data) == 0 || (!calls && result.Data[0] != '{' || calls && result.Data[0] != '[') || strings.Contains(string(result.Data), token) {
		return nil, ErrUnavailable
	}
	return result.Data, nil
}

// PublicError excludes raw transport and provider responses.
func PublicError(err error) string {
	for _, safe := range []error{ErrCredentials, ErrInsufficient, ErrUnavailable, ErrReplay, ErrRate, ErrRestricted} {
		if errors.Is(err, safe) {
			return safe.Error()
		}
	}
	return ""
}
