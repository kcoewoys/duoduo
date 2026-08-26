//go:build integration

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func request(t *testing.T, handler http.Handler, method, path, fingerprint string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var input io.Reader
	if body != nil {
		payload, _ := json.Marshal(body)
		input = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, input)
	req.Header.Set("X-Fingerprint", fingerprint)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func TestConcurrentClaim(t *testing.T) {
	if os.Getenv("MYSQL_DSN") == "" {
		t.Skip("integration database not configured")
	}
	os.Setenv("DEVICE_SECRET", "integration-secret")
	a, err := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	handler := a.server.Handler
	body := fmt.Sprintf("并发领取测试-%d", time.Now().UnixNano())
	created := request(t, handler, http.MethodPost, "/api/contents", "integration-owner", createRequest{Body: body})
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var result struct {
		Item queueItem `json:"item"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res := request(t, handler, http.MethodPost, "/api/contents/"+result.Item.ID+"/claim", fmt.Sprintf("claimant-%d", i), nil)
			if res.Code == http.StatusOK {
				successes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("expected exactly one winner, got %d", successes.Load())
	}
}
