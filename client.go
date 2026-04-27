package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Client is a minimal Odoo JSON-RPC client. Only read methods are
// exposed by the MCP layer; the transport itself is generic.
type Client struct {
	URL    string
	DB     string
	Login  string
	APIKey string

	HTTP *http.Client

	mu       sync.Mutex
	uid      int
	loggedIn bool
}

func NewClient(url, db, login, apiKey string) *Client {
	return &Client{
		URL:    url,
		DB:     db,
		Login:  login,
		APIKey: apiKey,
		HTTP:   &http.Client{Timeout: 60 * time.Second},
	}
}

type rpcReq struct {
	Jsonrpc string         `json:"jsonrpc"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

type rpcResp struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcErr         `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcErr) Error() string {
	return fmt.Sprintf("odoo error %d: %s", e.Code, e.Message)
}

// authenticate logs in via service "common" and caches the UID.
func (c *Client) authenticate(ctx context.Context) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loggedIn {
		return c.uid, nil
	}
	body := rpcReq{
		Jsonrpc: "2.0",
		Method:  "call",
		Params: map[string]any{
			"service": "common",
			"method":  "login",
			"args":    []any{c.DB, c.Login, c.APIKey},
		},
	}
	var raw rpcResp
	if err := c.do(ctx, body, &raw); err != nil {
		return 0, err
	}
	var uid int
	if err := json.Unmarshal(raw.Result, &uid); err != nil {
		return 0, fmt.Errorf("decode uid: %w", err)
	}
	if uid == 0 {
		return 0, fmt.Errorf("authentication failed (uid=0); check ODOO_LOGIN and ODOO_API_KEY")
	}
	c.uid = uid
	c.loggedIn = true
	return uid, nil
}

// ExecuteKw is internal — never exposed as an MCP tool. The MCP layer
// only calls it with a hard-coded list of read-only Odoo methods.
func (c *Client) ExecuteKw(ctx context.Context, model, method string, args []any, kwargs map[string]any) (json.RawMessage, error) {
	uid, err := c.authenticate(ctx)
	if err != nil {
		return nil, err
	}
	if kwargs == nil {
		kwargs = map[string]any{}
	}
	body := rpcReq{
		Jsonrpc: "2.0",
		Method:  "call",
		Params: map[string]any{
			"service": "object",
			"method":  "execute_kw",
			"args":    []any{c.DB, uid, c.APIKey, model, method, args, kwargs},
		},
	}
	var raw rpcResp
	if err := c.do(ctx, body, &raw); err != nil {
		return nil, err
	}
	return raw.Result, nil
}

// VersionInfo hits /web/webclient/version_info — useful for sanity checks.
func (c *Client) VersionInfo(ctx context.Context) (json.RawMessage, error) {
	body := rpcReq{
		Jsonrpc: "2.0",
		Method:  "call",
		Params:  map[string]any{},
	}
	var raw rpcResp
	if err := c.doAt(ctx, c.URL+"/web/webclient/version_info", body, &raw); err != nil {
		return nil, err
	}
	return raw.Result, nil
}

func (c *Client) do(ctx context.Context, body rpcReq, out *rpcResp) error {
	return c.doAt(ctx, c.URL+"/jsonrpc", body, out)
}

func (c *Client) doAt(ctx context.Context, endpoint string, body rpcReq, out *rpcResp) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("http: %w", err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(respBytes), 400))
	}
	if err := json.Unmarshal(respBytes, out); err != nil {
		return fmt.Errorf("decode response: %w (body=%s)", err, truncate(string(respBytes), 400))
	}
	if out.Error != nil {
		return out.Error
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
