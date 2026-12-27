package handler

import (
	"context"
	"fmt"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEKAccountAccess(t *testing.T) {
	token := "ek_" + strings.Repeat("a", 64)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.RequestURI() != "/api/v1/ek/account?before=9" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected request")
		}
		if calls == 2 {
			http.Redirect(w, r, "/other", 302)
			return
		}
		fmt.Fprint(w, `{"data":{"available_micro":"1"}}`)
	}))
	defer upstream.Close()
	t.Setenv("EK_GATEWAY_URL", upstream.URL)
	t.Setenv("EK_DEPLOYMENT_TOKEN", token)
	for _, status := range []int{403, 200, 502} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, status != 403)
		c.Request = httptest.NewRequest("GET", "/account?company_id=999&before=9&token=malicious", nil).WithContext(ctx)
		new(SystemHandler).EKAccount(c)
		if w.Code != status || strings.Contains(w.Body.String(), token) {
			t.Fatal(w.Code)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
