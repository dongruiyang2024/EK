package router

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestEKModelRoutes(t *testing.T) {
	t.Setenv("EK_STANDARD", "true")
	r := gin.New()
	g := &rbacGuards{}
	api := r.Group("/api/v1")
	RegisterModelRoutes(api, nil, nil, g)
	RegisterInitializationRoutes(api, nil, g)
	RegisterWeKnoraCloudRoutes(api, nil, g)
	if len(r.Routes()) != 2 {
		t.Fatal(r.Routes())
	}
	for _, path := range []string{"/models", "/models/old/debug", "/models/old/copy", "/initialization/initialize/old", "/initialization/remote/check", "/weknoracloud/credentials"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1"+path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
}
