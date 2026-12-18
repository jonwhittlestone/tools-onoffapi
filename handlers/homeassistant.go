package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// haClient is all onoffapi needs from Home Assistant's REST API (Feature 19).
// It's an interface so the handlers can be tested with a fake.
type haClient interface {
	State(ctx context.Context, entityID string) (string, error)
	Call(ctx context.Context, domain, service, entityID string) error
}

// httpHAClient talks to HA over the LAN with a long-lived access token.
type httpHAClient struct {
	base  string
	token string
	http  *http.Client
}

// newHAClient builds a client for baseURL (e.g. http://192.168.0.253:8123).
// Every call is capped at 2 s, so a dead HA can't hang the dashboard.
func newHAClient(baseURL, token string) *httpHAClient {
	return &httpHAClient{
		base:  strings.TrimRight(baseURL, "/"),
		token: token,
		http:  &http.Client{Timeout: 2 * time.Second},
	}
}

// State returns the entity's state string ("on", "off", "unavailable"…).
// GET /api/states/{entity_id}
func (c *httpHAClient) State(ctx context.Context, entityID string) (string, error) {
	var body struct {
		State string `json:"state"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/states/"+url.PathEscape(entityID), nil, &body); err != nil {
		return "", err
	}
	return body.State, nil
}

// Call runs a service on one entity.
// POST /api/services/{domain}/{service} with {"entity_id": …}
func (c *httpHAClient) Call(ctx context.Context, domain, service, entityID string) error {
	payload, _ := json.Marshal(map[string]string{"entity_id": entityID})
	return c.do(ctx, http.MethodPost, "/api/services/"+url.PathEscape(domain)+"/"+url.PathEscape(service), payload, nil)
}

func (c *httpHAClient) do(ctx context.Context, method, path string, payload []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("home assistant: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("home assistant: %s %s: %s", method, path, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
