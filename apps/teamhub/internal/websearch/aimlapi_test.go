package websearch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAIMLAPISearchRunsSearch1APIOnTheToolbox(t *testing.T) {
	fake := newFakeProviders(t, func(w http.ResponseWriter, r seen) {
		if r.method != http.MethodPost || r.path != "/aimlapi/v1/tools/run" {
			t.Errorf("unexpected %s %s", r.method, r.path)
		}
		writeJSON(w, 200, `{"id":"run","tool":"search1api/search","status":"completed","is_error":false,
			"output":{"results":[{"title":"Go <b>1.27</b>","link":"https://go.dev/blog/go1.27","snippet":"Go 1.27 is out.",
			"published_date":"2026-08-19"},{"title":"bad","link":"ftp://go.dev"}]},"cost":{"actual_usd":0.0013}}`)
	})
	s, keys := newTestService(t, fake)
	saveRaw(t, s, keys, AIMLAPI, "aimlapi-secret", "unverified")
	request, err := Normalize(Request{Command: CommandSearch, Backend: AIMLAPI, Query: "go release", Limit: 3,
		Recency: "year", Sites: []string{"go.dev", "golang.org"}})
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := s.Run(t.Context(), request)
	want := Result{Title: "Go 1.27", URL: "https://go.dev/blog/go1.27", Snippet: "Go 1.27 is out.", PublishedAt: "2026-08-19"}
	if err != nil || outcome.Backend != AIMLAPI || len(outcome.Results) != 1 || outcome.Results[0] != want {
		t.Fatalf("Run = %+v, %v", outcome, err)
	}
	got := fake.seen()[0]
	input := got.body["input"].(map[string]any)
	if got.auth != "Bearer aimlapi-secret" || got.body["tool"] != "search1api/search" || got.body["max_cost_usd"] != maxRunCostUSD ||
		input["query"] != "go release" || input["max_results"] != float64(3) || input["time_range"] != "year" ||
		len(input["include_sites"].([]any)) != 2 {
		t.Fatalf("toolbox request = auth %q, body %+v", got.auth, got.body)
	}
	// A successful call proves a key the Toolbox has no endpoint to check.
	if keys.rows[string(AIMLAPI)].State != "verified" {
		t.Fatalf("state after a call = %q", keys.rows[string(AIMLAPI)].State)
	}
}

func TestAIMLAPIOpenReadsThePageOrReportsItUnreadable(t *testing.T) {
	long := strings.Repeat("x", MaxMarkdown+1)
	fake := newFakeProviders(t, func(w http.ResponseWriter, r seen) {
		if r.body["tool"] != "exa/contents" || r.body["max_cost_usd"] != nil {
			t.Errorf("open body = %+v", r.body)
		}
		input := r.body["input"].(map[string]any)
		switch input["urls"].([]any)[0] {
		case "https://e.example/long":
			if input["text"].(map[string]any)["maxCharacters"] != float64(MaxMarkdown+1) {
				t.Errorf("contents input = %+v", input)
			}
			writeJSON(w, 200, `{"status":"completed","is_error":false,"output":{"results":[{"url":"https://e.example/long",
				"title":"Long","text":"`+long+`"}],"statuses":[{"status":"success"}]}}`)
		case "https://e.example/failed":
			writeJSON(w, 200, `{"status":"failed","is_error":true,"output":null}`)
		default:
			writeJSON(w, 200, `{"status":"completed","is_error":false,"output":{"results":[],"statuses":[{"status":"error"}]}}`)
		}
	})
	s, keys := newTestService(t, fake)
	saveRaw(t, s, keys, AIMLAPI, "aimlapi-secret", "verified")
	open := func(link string) (Outcome, error) {
		request, err := Normalize(Request{Command: CommandOpen, Backend: AIMLAPI, URL: link})
		if err != nil {
			t.Fatal(err)
		}
		return s.Run(t.Context(), request)
	}
	outcome, err := open("https://e.example/long")
	if err != nil || outcome.Page.Title != "Long" || !outcome.Page.Truncated || len(outcome.Page.Markdown) != MaxMarkdown {
		t.Fatalf("long page = %v", err)
	}
	for _, link := range []string{"https://e.example/gone", "https://e.example/failed"} {
		var failure *Failure
		if _, err := open(link); !errors.As(err, &failure) || failure.Code != CodePageUnreadable {
			t.Fatalf("%s = %#v", link, err)
		}
	}
}

func TestAIMLAPIRefusalsAreClassified(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   Code
	}{{401, CodeKeyRejected}, {402, CodeQuotaExhausted}, {429, CodeRateLimited}} {
		fake := newFakeProviders(t, func(w http.ResponseWriter, r seen) {
			writeJSON(w, tc.status, `{"error":{"message":"no"}}`)
		})
		s, keys := newTestService(t, fake)
		view, err := s.SaveKey(t.Context(), AIMLAPI, "aimlapi-secret")
		if err != nil || view.KeyState != "unverified" || view.OfficialKeyCheck || len(fake.seen()) != 0 {
			t.Fatalf("SaveKey = %+v, %v, calls %d", view, err, len(fake.seen()))
		}
		request := search("q")
		request.Backend = AIMLAPI
		_, err = s.Run(t.Context(), request)
		var failure *Failure
		if !errors.As(err, &failure) || failure.Code != tc.want {
			t.Fatalf("%d: Run = %#v, state %q", tc.status, err, keys.rows[string(AIMLAPI)].State)
		}
	}
}

func TestAIMLAPIKeyGoesOnlyToTheToolboxHost(t *testing.T) {
	if p := newProviders(Endpoints{}); p.endpoints.AIMLAPI != "https://tools.aimlapi.com" {
		t.Fatalf("default AI/ML API URL = %q", p.endpoints.AIMLAPI)
	}
	// A redirect to another host is never followed, so the key stays home.
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Errorf("the key reached another host")
		}
		writeJSON(w, 200, `{"status":"completed","output":{"results":[]}}`)
	}))
	defer other.Close()
	toolbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/v1/tools/run", http.StatusTemporaryRedirect)
	}))
	defer toolbox.Close()
	p := newProviders(Endpoints{AIMLAPI: toolbox.URL})
	request, err := Normalize(Request{Command: CommandSearch, Backend: AIMLAPI, Query: "q"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = p.run(t.Context(), AIMLAPI, "aimlapi-secret", request)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Code != CodeProviderUnavailable || elsewhere.Load() != 0 {
		t.Fatalf("redirect: %#v, calls elsewhere %d", err, elsewhere.Load())
	}
}

func TestAIMLAPIComesLastSoSavedKeysKeepTheirDefault(t *testing.T) {
	fake := newFakeProviders(t, func(w http.ResponseWriter, r seen) {})
	s, keys := newTestService(t, fake)
	saveRaw(t, s, keys, AIMLAPI, "aimlapi-secret", "verified")
	list, err := s.List(t.Context(), false)
	if err != nil || list.DefaultSearch != AIMLAPI {
		t.Fatalf("alone: default %q, %v", list.DefaultSearch, err)
	}
	saveRaw(t, s, keys, Exa, "exa-secret", "verified")
	list, err = s.List(t.Context(), false)
	if err != nil || list.DefaultSearch != Exa || keyOrder[len(keyOrder)-1] != AIMLAPI {
		t.Fatalf("with Exa: default %q, %v", list.DefaultSearch, err)
	}
}
