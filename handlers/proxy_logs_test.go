package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestProxyLogAnalysisRejectsInvalidInputs(t *testing.T) {
	r := gin.New()
	r.POST("/log-analysis", (&LogAnalysisHandler{}).Start)
	now := time.Now()
	for _, req := range []map[string]any{
		{"start_at": now, "end_at": now},
		{"start_at": now.Add(-8 * 24 * time.Hour), "end_at": now},
		{"start_at": now, "end_at": now.Add(time.Hour)},
	} {
		req["site_id"] = -1
		data, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/log-analysis", bytes.NewReader(data)))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}
