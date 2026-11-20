package forge

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

const publicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPlaceholderPlaceholderPlaceholder1"

func TestAddSigningKeyPerForge(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		adapter func(*Client, string) SigningKeyUploader
		path    string
		check   func(map[string]string) bool
	}{
		"GitHub": {
			adapter: func(c *Client, api string) SigningKeyUploader {
				return &GitHubAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			path:  "/user/ssh_signing_keys",
			check: func(b map[string]string) bool { return b["title"] == "laptop" && b["key"] == publicKey },
		},
		"GitLab": {
			adapter: func(c *Client, api string) SigningKeyUploader {
				return &GitLabAdapter{Client: c, API: api, Project: "g/r"}
			},
			path:  "/user/keys",
			check: func(b map[string]string) bool { return b["usage_type"] == "signing" && b["key"] == publicKey },
		},
		"Forgejo": {
			adapter: func(c *Client, api string) SigningKeyUploader {
				return &ForgejoAdapter{Client: c, API: api, Owner: "o", Repo: "r"}
			},
			path:  "/user/keys",
			check: func(b map[string]string) bool { return b["key"] == publicKey && b["title"] == "laptop" },
		},
	} {
		server, got := requestServer(t, http.StatusCreated, `{"id":1}`)
		client := &Client{HTTP: server.Client(), Token: "tok", UserAgent: "test"}

		if err := tc.adapter(client, server.URL).AddSigningKey(context.Background(), "laptop", publicKey); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got.method != http.MethodPost || got.path != tc.path || got.auth != "Bearer tok" || !tc.check(got.body) {
			t.Errorf("%s: verzoek = %+v", name, got)
		}
	}
}

func TestAddSigningKeyKnowsWhenTheKeyIsThere(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status int
		reply  string
		want   func(error) bool
	}{
		"GitHub, in gebruik": {http.StatusUnprocessableEntity, `{"message":"Validation Failed","errors":[{"message":"key is already in use"}]}`, func(err error) bool { return errors.Is(err, ErrKeyExists) }},
		"GitLab, bezet":      {http.StatusBadRequest, `{"message":{"key":["has already been taken"]}}`, func(err error) bool { return errors.Is(err, ErrKeyExists) }},
		"Forgejo, gebruikt":  {http.StatusUnprocessableEntity, `{"message":"Key content has been used as non-deploy key"}`, func(err error) bool { return errors.Is(err, ErrKeyExists) }},
		"ongeldig":           {http.StatusUnprocessableEntity, `{"message":"Invalid key"}`, func(err error) bool { var r *RejectedError; return errors.As(err, &r) }},
		"geen toegang":       {http.StatusForbidden, `{}`, func(err error) bool { return errors.Is(err, ErrNoAccess) }},
	} {
		server, _ := requestServer(t, tc.status, tc.reply)
		adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), Token: "tok"}, API: server.URL, Owner: "o", Repo: "r"}

		if err := adapter.AddSigningKey(context.Background(), "laptop", publicKey); err == nil || !tc.want(err) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Zonder token gaat er niets over de lijn.
	server, got := requestServer(t, http.StatusCreated, `{}`)
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client()}, API: server.URL, Owner: "o", Repo: "r"}
	if err := adapter.AddSigningKey(context.Background(), "laptop", publicKey); !errors.Is(err, ErrNoAccess) || got.method != "" {
		t.Errorf("zonder token = %v, %+v", err, got)
	}
}
