-- +goose Up
-- AI/ML API joins the web search backends that take a saved key. It comes
-- last in TeamHub's order, so a deployment's default search does not change.
ALTER TABLE web_search_keys DROP CONSTRAINT web_search_keys_backend_check;
ALTER TABLE web_search_keys ADD CONSTRAINT web_search_keys_backend_check
    CHECK (backend IN ('you', 'tavily', 'brave', 'firecrawl', 'exa', 'aimlapi'));
ALTER TABLE web_search_settings DROP CONSTRAINT web_search_settings_default_backend_check;
ALTER TABLE web_search_settings ADD CONSTRAINT web_search_settings_default_backend_check
    CHECK (default_backend IN ('you', 'tavily', 'brave', 'firecrawl', 'exa', 'aimlapi', 'duckduckgo'));

-- +goose Down
DELETE FROM web_search_keys WHERE backend = 'aimlapi';
UPDATE web_search_settings SET default_backend = NULL WHERE default_backend = 'aimlapi';
ALTER TABLE web_search_keys DROP CONSTRAINT web_search_keys_backend_check;
ALTER TABLE web_search_keys ADD CONSTRAINT web_search_keys_backend_check
    CHECK (backend IN ('you', 'tavily', 'brave', 'firecrawl', 'exa'));
ALTER TABLE web_search_settings DROP CONSTRAINT web_search_settings_default_backend_check;
ALTER TABLE web_search_settings ADD CONSTRAINT web_search_settings_default_backend_check
    CHECK (default_backend IN ('you', 'tavily', 'brave', 'firecrawl', 'exa', 'duckduckgo'));
