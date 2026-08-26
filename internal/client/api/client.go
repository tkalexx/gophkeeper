// Package api — HTTP-клиент сервера GophKeeper.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/tkalexx/gophkeeper/internal/domain"
)

// Client обращается к REST API GophKeeper.
type Client struct {
	base   string
	token  string
	client *http.Client
}

// New создаёт API-клиент для baseURL (например http://localhost:8080).
func New(baseURL string) *Client {
	return &Client{
		base:   trimSlash(baseURL),
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

// SetToken задаёт Bearer-токен для аутентифицированных запросов.
func (c *Client) SetToken(token string) {
	c.token = token
}

// AuthResponse — ответ register/login с JWT и общей солью мастер-ключа.
type AuthResponse struct {
	Token string `json:"token"`
	Salt  []byte `json:"salt"`
	Error string `json:"error"`
}

// Register создаёт учётную запись с клиентской солью и возвращает JWT + salt.
func (c *Client) Register(login, password string, salt []byte) (*AuthResponse, error) {
	var resp AuthResponse
	if err := c.doJSON(http.MethodPost, "/api/v1/register", map[string]any{
		"login": login, "password": password, "salt": salt,
	}, false, &resp); err != nil {
		return nil, err
	}
	if resp.Token == "" {
		return nil, fmt.Errorf("register: %s", nonempty(resp.Error, "failed"))
	}
	c.token = resp.Token
	return &resp, nil
}

// Login аутентифицирует пользователя и возвращает JWT + salt аккаунта.
func (c *Client) Login(login, password string) (*AuthResponse, error) {
	var resp AuthResponse
	if err := c.doJSON(http.MethodPost, "/api/v1/login", map[string]string{
		"login": login, "password": password,
	}, false, &resp); err != nil {
		return nil, err
	}
	if resp.Token == "" {
		return nil, fmt.Errorf("login: %s", nonempty(resp.Error, "failed"))
	}
	c.token = resp.Token
	return &resp, nil
}

// PullResponse — ответ sync pull.
type PullResponse struct {
	Items          []domain.VaultItem `json:"items"`
	LatestRevision int64              `json:"latest_revision"`
}

// Pull загружает изменения с указанной ревизии.
func (c *Client) Pull(since int64) (*PullResponse, error) {
	path := "/api/v1/sync?since=" + url.QueryEscape(strconv.FormatInt(since, 10))
	var resp PullResponse
	if err := c.doJSON(http.MethodGet, path, nil, true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// PushItem — одна запись в sync push.
type PushItem struct {
	ID               string          `json:"id"`
	Type             domain.ItemType `json:"type"`
	Payload          []byte          `json:"payload"`
	Nonce            []byte          `json:"nonce"`
	Deleted          bool            `json:"deleted"`
	ExpectedRevision int64           `json:"expected_revision"`
}

// PushResponse — результат sync push.
type PushResponse struct {
	Items          []domain.VaultItem `json:"items"`
	LatestRevision int64              `json:"latest_revision"`
	Conflicts      []string           `json:"conflicts"`
}

// Push отправляет локальные dirty-записи на сервер.
func (c *Client) Push(items []PushItem) (*PushResponse, error) {
	var resp PushResponse
	if err := c.doJSON(http.MethodPost, "/api/v1/sync", map[string]any{"items": items}, true, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) doJSON(method, path string, body any, auth bool, dest any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		if c.token == "" {
			return domain.ErrUnauthorized
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var er struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &er)
		return fmt.Errorf("api %s: %s", res.Status, nonempty(er.Error, string(data)))
	}
	if dest == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.Unmarshal(data, dest)
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func nonempty(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
