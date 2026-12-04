package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDebugHeapRequiresAdmin(t *testing.T) {
	ts, _ := newTestServer(t, Options{
		Users: []User{
			{Name: "reader", Token: "viewer", Role: RoleViewer},
			{Name: "boss", Token: "admin-token", Role: RoleAdmin},
		},
	})
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/debug/pprof/heap", nil)
	req.Header.Set("Authorization", "Bearer viewer")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer status=%d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/debug/pprof/heap", nil)
	req.Header.Set("Authorization", "Bearer admin-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin status=%d body=%s", resp.StatusCode, body)
	}
	if len(body) < 32 {
		t.Fatalf("heap profile too small: %d", len(body))
	}
	if cd := resp.Header.Get("Content-Disposition"); cd == "" {
		t.Fatal("missing Content-Disposition")
	}
}

func TestDebugHeapRoutesDoNotServeFrontend(t *testing.T) {
	ts, _ := newTestServer(t, Options{
		Users: []User{
			{Name: "reader", Token: "viewer", Role: RoleViewer},
			{Name: "boss", Token: "admin-token", Role: RoleAdmin},
		},
	})
	// Do not follow redirects: a redirect into the dashboard is still the wrong response.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	paths := []string{
		"/debug/pprof/heap",
		"/debug/pprof/heap/",
		"/api/v1/debug/pprof/heap",
		"/api/v1/debug/pprof/heap/",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			status, ctype, disp, body := heapRequest(t, client, ts.URL+path, "")
			if status != http.StatusUnauthorized || strings.Contains(ctype, "text/html") || strings.Contains(body, "<h1>monitord") {
				t.Fatalf("anonymous status=%d type=%s body=%s", status, ctype, body)
			}
			status, ctype, disp, body = heapRequest(t, client, ts.URL+path, "viewer")
			if status != http.StatusForbidden || strings.Contains(ctype, "text/html") || strings.Contains(body, "<h1>monitord") {
				t.Fatalf("viewer status=%d type=%s body=%s", status, ctype, body)
			}
			status, ctype, disp, body = heapRequest(t, client, ts.URL+path, "admin-token")
			raw := []byte(body)
			if status != http.StatusOK || ctype != "application/octet-stream" || !strings.Contains(disp, "heap.pprof") || len(raw) < 32 || raw[0] != 0x1f || raw[1] != 0x8b {
				t.Fatalf("frontend swallowed heap profile: status=%d type=%s disp=%s len=%d", status, ctype, disp, len(raw))
			}
		})
	}

	status, ctype, _, body := heapRequest(t, client, ts.URL+"/", "")
	// Unbuilt binaries use the placeholder page; CI embeds the real dashboard.
	if status != http.StatusOK || !strings.Contains(ctype, "text/html") || (!strings.Contains(body, "monitord") && !strings.Contains(body, `id="app"`)) {
		t.Fatalf("dashboard status=%d type=%s body=%s", status, ctype, body)
	}
	status, ctype, _, body = heapRequest(t, client, ts.URL+"/debug/pprof/goroutine", "admin-token")
	if status != http.StatusNotFound || strings.Contains(ctype, "text/html") || strings.Contains(body, "<h1>monitord") {
		t.Fatalf("other pprof status=%d type=%s body=%s", status, ctype, body)
	}
}

func TestDebugHeapOpenWhenAnonymous(t *testing.T) {
	ts, _ := newTestServer(t, Options{})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/debug/pprof/heap", "/api/v1/debug/pprof/heap"} {
		status, ctype, disp, body := heapRequest(t, client, ts.URL+path, "")
		raw := []byte(body)
		if status != http.StatusOK || ctype != "application/octet-stream" || !strings.Contains(disp, "heap.pprof") || len(raw) < 32 || raw[0] != 0x1f || raw[1] != 0x8b {
			t.Fatalf("%s status=%d type=%s disp=%s len=%d", path, status, ctype, disp, len(raw))
		}
	}
}

func heapRequest(t *testing.T, client *http.Client, url, token string) (int, string, string, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"), string(body)
}
