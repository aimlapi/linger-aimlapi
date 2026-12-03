package websearch

import (
	"context"
	"encoding/json"
	"net/http"
)

// The AI/ML API Toolbox runs one hosted tool per call. Search1API's search
// takes the same recency names and a domain list; Exa's contents reads a
// page. maxRunCostUSD caps what one search may cost: its price depends on
// the results, so the Toolbox refuses it without a cap, and it quotes at most
// $0.0026 today.
const (
	aimlapiSearchTool = "search1api/search"
	aimlapiOpenTool   = "exa/contents"
	maxRunCostUSD     = 0.01
)

// aimlapiRun is the Toolbox's answer to one run. A run the tool itself
// failed reports is_error with 200.
type aimlapiRun[T any] struct {
	Status  string `json:"status"`
	IsError bool   `json:"is_error"`
	Output  T      `json:"output"`
}

// aimlapiCall runs tool with input on the Toolbox and decodes its output.
func aimlapiCall[T any](ctx context.Context, p *providers, key, command, tool string, input map[string]any) (T, error) {
	var run aimlapiRun[T]
	body := map[string]any{"tool": tool, "input": input}
	if command == CommandSearch {
		body["max_cost_usd"] = maxRunCostUSD
	}
	a, err := p.call(ctx, http.MethodPost, p.endpoints.AIMLAPI+"/v1/tools/run", bearer(key), body)
	if err != nil {
		return run.Output, err
	}
	if err := classify(AIMLAPI, command, a); err != nil {
		return run.Output, err
	}
	if json.Unmarshal(a.body, &run) != nil {
		return run.Output, &Failure{Code: CodeProviderUnavailable}
	}
	if run.IsError || run.Status != "completed" {
		if command == CommandOpen {
			return run.Output, &Failure{Code: CodePageUnreadable}
		}
		return run.Output, &Failure{Code: CodeProviderUnavailable}
	}
	return run.Output, nil
}

// aimlapiSearch asks Search1API, through the Toolbox, for results.
func (p *providers) aimlapiSearch(ctx context.Context, key string, request Request) (Outcome, error) {
	input := map[string]any{"query": request.Query, "max_results": request.Limit}
	if request.Recency != "" {
		input["time_range"] = request.Recency
	}
	if len(request.Sites) > 0 {
		input["include_sites"] = request.Sites
	}
	output, err := aimlapiCall[struct {
		Results []struct {
			Title         string `json:"title"`
			Link          string `json:"link"`
			Snippet       string `json:"snippet"`
			PublishedDate string `json:"published_date"`
		} `json:"results"`
	}](ctx, p, key, CommandSearch, aimlapiSearchTool, input)
	if err != nil {
		return Outcome{}, err
	}
	results := make([]Result, 0, len(output.Results))
	for _, item := range output.Results {
		results = appendResult(results, item.Title, item.Link, item.Snippet, item.PublishedDate)
	}
	return Outcome{Results: limitResults(results, request.Limit)}, nil
}

// aimlapiContents reads one page through Exa's contents on the Toolbox. One
// character past MaxMarkdown is asked for so a cut page is marked truncated.
func (p *providers) aimlapiContents(ctx context.Context, key, pageURL string) (Outcome, error) {
	output, err := aimlapiCall[struct {
		Results []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"results"`
		Statuses []struct {
			Status string `json:"status"`
		} `json:"statuses"`
	}](ctx, p, key, CommandOpen, aimlapiOpenTool, map[string]any{
		"urls": []string{pageURL}, "text": map[string]any{"maxCharacters": MaxMarkdown + 1},
	})
	if err != nil {
		return Outcome{}, err
	}
	if len(output.Results) == 0 || len(output.Statuses) > 0 && output.Statuses[0].Status == "error" {
		return Outcome{}, &Failure{Code: CodePageUnreadable}
	}
	item := output.Results[0]
	return pageOutcome(pageURL, item.URL, item.Title, item.Text)
}
