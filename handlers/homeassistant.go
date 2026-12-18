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
	// Entity is State plus the attributes onoffapi uses (a light's brightness).
	Entity(ctx context.Context, entityID string) (haEntity, error)
	Call(ctx context.Context, domain, service, entityID string) error
	// CallData is Call with a full service body (e.g. brightness_pct).
	CallData(ctx context.Context, domain, service string, data map[string]any) error
}

// haEntity is one entity's state; Brightness is HA's 0–255 (0 if none).
type haEntity struct {
	State      string
	Brightness int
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
	e, err := c.Entity(ctx, entityID)
	return e.State, err
}

// Entity reads the state and brightness. GET /api/states/{entity_id}
func (c *httpHAClient) Entity(ctx context.Context, entityID string) (haEntity, error) {
	var body struct {
		State      string `json:"state"`
		Attributes struct {
			Brightness *int `json:"brightness"` // null while a light is off
		} `json:"attributes"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/states/"+url.PathEscape(entityID), nil, &body); err != nil {
		return haEntity{}, err
	}
	e := haEntity{State: body.State}
	if body.Attributes.Brightness != nil {
		e.Brightness = *body.Attributes.Brightness
	}
	return e, nil
}

// Call runs a service on one entity.
// POST /api/services/{domain}/{service} with {"entity_id": …}
func (c *httpHAClient) Call(ctx context.Context, domain, service, entityID string) error {
	return c.CallData(ctx, domain, service, map[string]any{"entity_id": entityID})
}

// CallData runs a service with a full body.
// POST /api/services/{domain}/{service}
func (c *httpHAClient) CallData(ctx context.Context, domain, service string, data map[string]any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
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
