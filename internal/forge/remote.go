// Package forge herkent de forge achter een remote (GitHub, GitLab, Forgejo/Gitea, Bitbucket,
// Azure DevOps) en vraagt die om de CI-status van een commit.
//
// Zonder voorkeur voor een forge: de app kiest de adapter aan het adres van de remote, en herkent
// hij de forge niet, dan is er gewoon niets. Het package weet niets van git of van de app;
// internal/services geeft het een remote-URL, een token (of geen) en een plek om per host te
// onthouden welke forge het is.
package forge

import (
	"net/url"
	"strings"
)

// hostAliases zijn namen die een forge alleen voor git over ssh gebruikt. De API en de website zitten op
// de gewone naam, en daaronder staat ook het token in de kluis.
var hostAliases = map[string]string{
	"ssh.github.com":       "github.com",
	"altssh.gitlab.com":    "gitlab.com",
	"ssh.bitbucket.org":    "bitbucket.org",
	"altssh.bitbucket.org": "bitbucket.org",
	"ssh.dev.azure.com":    azureHost,
	// Ook organisaties met het oude adres gebruiken over ssh de vorm v3/org/project/repo.
	"vs-ssh.visualstudio.com": azureHost,
}

func canonicalHost(host string) string {
	host = strings.ToLower(host)
	if canonical, ok := hostAliases[host]; ok {
		return canonical
	}

	return host
}

// Remote is een remote-adres, uit elkaar gehaald.
type Remote struct {
	// Scheme is "https" of "http", of "ssh" voor alles over ssh (ook `git@host:pad` en git://).
	Scheme string
	// Host is de naam van de server in kleine letters, zonder poort; een ssh-alias (hostAliases) is
	// vervangen door de gewone naam.
	Host string
	// Port is de poort van de webserver bij http(s); leeg voor de standaardpoort. Bij ssh is hij
	// altijd leeg: de poort van ssh zegt niets over die van de web-API.
	Port string
	// Path is het pad van de repository, zonder ".git" en zonder schuine strepen aan de randen:
	// "eigenaar/repo", of bij GitLab met subgroepen "groep/sub/repo".
	Path string
}

// ParseRemote haalt een remote-adres uit elkaar: `https://host/eigenaar/repo(.git)`,
// `ssh://git@host[:poort]/…`, `git@host:eigenaar/repo` (scp-stijl) of `git://host/…`. Een lokaal
// pad, file:// of een adres zonder eigenaar en repository geeft ok false.
func ParseRemote(raw string) (Remote, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Remote{}, false
	}
	if strings.Contains(raw, "://") {
		return parseURL(raw)
	}

	return parseSCP(raw)
}

func parseURL(raw string) (Remote, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return Remote{}, false
	}

	remote := Remote{Host: canonicalHost(parsed.Hostname())}
	switch scheme := strings.ToLower(parsed.Scheme); scheme {
	case "https", "http":
		remote.Scheme = scheme
		remote.Port = parsed.Port()
		if (scheme == "https" && remote.Port == "443") || (scheme == "http" && remote.Port == "80") {
			remote.Port = ""
		}
	case "ssh", "git", "git+ssh", "ssh+git":
		remote.Scheme = "ssh"
	default:
		return Remote{}, false
	}

	path, ok := cleanPath(parsed.Path)
	if !ok {
		return Remote{}, false
	}
	remote.Path = webPath(remote.Host, path)

	return remote, true
}

// parseSCP leest `[gebruiker@]host:pad`, zoals git dat doet: een dubbele punt vóór de eerste
// schuine streep. Een Windows-pad als `C:\repo` of `C:/repo` is lokaal.
func parseSCP(raw string) (Remote, bool) {
	colon := strings.Index(raw, ":")
	if colon < 0 || strings.ContainsAny(raw[:colon], `/\`) {
		return Remote{}, false
	}

	host := raw[:colon]
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	// Eén letter is een stationsletter; [host:poort] is een vorm die forges niet gebruiken.
	if len(host) < 2 || strings.ContainsAny(host, "[] ") {
		return Remote{}, false
	}

	path, ok := cleanPath(raw[colon+1:])
	if !ok {
		return Remote{}, false
	}

	host = canonicalHost(host)
	if host == azureHost {
		if path, ok = unescapePath(path); !ok {
			return Remote{}, false
		}
	}

	return Remote{Scheme: "ssh", Host: host, Path: webPath(host, path)}, true
}

// unescapePath decodeert de delen van het pad van een ssh-adres van Azure DevOps, dat spaties als %20 schrijft. Daarna
// gelden de regels van cleanPath weer, en een deel mag geen schuine streep verstopt hebben.
func unescapePath(path string) (string, bool) {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil || strings.Contains(decoded, "/") {
			return "", false
		}
		parts[i] = decoded
	}

	return cleanPath(strings.Join(parts, "/"))
}

// webPath maakt van het pad dat Azure DevOps over ssh gebruikt (v3/org/project/repo) dat van de website
// (org/project/_git/repo), zodat beide adressen dezelfde repository noemen.
func webPath(host, path string) string {
	parts := strings.Split(path, "/")
	if host != azureHost || len(parts) != 4 || parts[0] != "v3" {
		return path
	}

	return parts[1] + "/" + parts[2] + "/_git/" + parts[3]
}

// cleanPath maakt van het pad van een remote "eigenaar/repo": zonder schuine strepen aan de
// randen en zonder ".git". Minstens twee delen, en geen lege delen, "." of "..".
func cleanPath(path string) (string, bool) {
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.TrimSuffix(path, "/")

	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `\?#`) {
			return "", false
		}
	}

	return path, true
}

// WebHost is de host met de poort als die niet de standaard is: "git.example.com:3000". Hiermee
// onthoudt de app per server welke forge het is.
func (r Remote) WebHost() string {
	if r.Port == "" {
		return r.Host
	}

	return r.Host + ":" + r.Port
}

// WebURL is het adres van de webserver: bij ssh https op dezelfde host, de gebruikelijke opzet.
func (r Remote) WebURL() string {
	scheme := r.Scheme
	if scheme != "http" {
		scheme = "https"
	}

	return scheme + "://" + r.WebHost()
}

// Owner en Name zijn het eerste en het laatste deel van het pad: bij GitHub en Forgejo de eigenaar
// en de naam van de repository.
func (r Remote) Owner() string {
	owner, _, _ := strings.Cut(r.Path, "/")

	return owner
}

// Name is het laatste deel van het pad: de naam van de repository.
func (r Remote) Name() string {
	return r.Path[strings.LastIndex(r.Path, "/")+1:]
}
