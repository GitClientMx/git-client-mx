package forge

import (
	"errors"
	"net"
	"net/http"
	"strings"
)

// errRedirect is de fout als een forge de app naar een ander schema of een andere host stuurt.
var errRedirect = errors.New("forge: redirect naar een ander schema of een andere host geweigerd")

const maxRedirects = 5

// checkRedirect staat alleen redirects toe die schema en host van het eerste verzoek houden. Zo gaat
// het token niet mee naar een andere host, en niet van https naar http (Go haalt Authorization daar
// niet weg).
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("forge: te veel redirects")
	}

	first := via[0].URL
	if req.URL.Scheme != first.Scheme || !strings.EqualFold(req.URL.Host, first.Host) {
		return errRedirect
	}

	return nil
}

// safeClient geeft client met checkRedirect, tenzij de aanroeper zelf een CheckRedirect koos.
func safeClient(client *http.Client) *http.Client {
	if client == nil {
		client = http.DefaultClient
	}
	if client.CheckRedirect != nil {
		return client
	}

	copied := *client
	copied.CheckRedirect = checkRedirect

	return &copied
}

// IsPrivateHost zegt of host (met of zonder poort) een IP-adres is in een privé-, loopback- of
// link-local-bereik, of "localhost". Een naam zegt de app zonder DNS niets; die geldt als publiek.
func IsPrivateHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}
