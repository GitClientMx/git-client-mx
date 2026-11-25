package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedirectToOtherHostDropsRequest(t *testing.T) {
	var leaked bool
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization") != ""
	}))
	defer other.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer origin.Close()

	client := safeClient(&http.Client{})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, origin.URL, http.NoBody)
	req.Header.Set("Authorization", "Bearer geheim")
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatal("redirect naar andere host is toegestaan")
	}
	if leaked {
		t.Error("token ging mee naar de andere host")
	}
}

func TestRedirectOnSameHostIsAllowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ander", http.StatusFound)
		}
	}))
	defer srv.Close()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, http.NoBody)
	resp, err := safeClient(&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestIsPrivateHost(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1": true, "127.0.0.1:3000": true, "192.168.1.5": true, "10.0.0.1:8080": true,
		"169.254.1.1": true, "[::1]:80": true, "localhost": true, "localhost:3000": true,
		"8.8.8.8": false, "git.example.com": false, "forgejo.thuisserver.local:2222": false,
	} {
		if got := IsPrivateHost(host); got != want {
			t.Errorf("IsPrivateHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestDetectSkipsPrivateHostWhenNotAllowed(t *testing.T) {
	remote, calls := server(t, map[string]http.HandlerFunc{"/api/v1/version": json200(`{"version":"1.0"}`)})
	d := &Detector{AllowPrivate: func(string) bool { return false }}

	if got := d.Detect(context.Background(), remote); got != Unknown || calls.Load() != 0 {
		t.Errorf("Detect = %q met %d verzoeken, wil Unknown zonder verzoeken", got, calls.Load())
	}
}

func TestGuardPrivateRefusesNameResolvingToLoopback(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()

	// "localhost" is een naam die bij het verbinden naar 127.0.0.1 wijst.
	url := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if resp, err := guardPrivate(&http.Client{}, func(string) bool { return false }).Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("verbinding naar een privéadres via een naam is toegestaan")
	}
	if hits != 0 {
		t.Errorf("server kreeg %d verzoeken, wil 0", hits)
	}

	resp, err := guardPrivate(&http.Client{}, func(string) bool { return true }).Do(req)
	if err != nil {
		t.Fatalf("toegestane host mislukt: %v", err)
	}
	resp.Body.Close()
}
