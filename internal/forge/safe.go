package forge

import (
	"context"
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

// downloadClient geeft een kopie van client die een redirect naar een andere host volgt, voor een ondertekende downloadlink.
// Het schema blijft hetzelfde, een privé- of loopbackadres is alleen goed als het dezelfde host is als die van het eerste
// verzoek, en er gaat geen header mee behalve Accept en User-Agent: het token, een cookie of een eigen header haalt deze
// functie zelf weg, want Go doet dat alleen voor een ander domein en niet als alleen de poort verschilt. Een client met een eigen CheckRedirect blijft zoals hij is, net als bij safeClient.
func downloadClient(client *http.Client) *http.Client {
	if client == nil {
		client = http.DefaultClient
	}
	if client.CheckRedirect != nil {
		return client
	}

	copied := *client
	copied.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("forge: te veel redirects")
		}

		first := via[0].URL
		if req.URL.Scheme != first.Scheme || (IsPrivateHost(req.URL.Host) && !strings.EqualFold(req.URL.Hostname(), first.Hostname())) {
			return errRedirect
		}
		// Een ondertekende link heeft geen inlog nodig: alleen wat een gewoon verzoek vraagt gaat mee. Een lijst van wat mag, geen
		// lijst van wat niet mag: Authorization, Cookie en een eigen tokenheader (wat de aanroeper ook zette) blijven zo thuis.
		for name := range req.Header {
			if !strings.EqualFold(name, "Accept") && !strings.EqualFold(name, "User-Agent") {
				req.Header.Del(name)
			}
		}

		return nil
	}

	// Een redirect naar een naam die naar een privé-adres wijst, komt langs CheckRedirect (dat ziet alleen IP-adressen); de dial
	// weigert het adres zelf. Alleen de host van het eerste verzoek mag privé zijn: een forge op het eigen netwerk.
	return guardPrivateCtx(&copied, func(ctx context.Context, host string) bool {
		first, _ := ctx.Value(downloadKey{}).(string)

		return first != "" && strings.EqualFold(first, host)
	})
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

// errPrivateAddress is de fout als een naam bij het verbinden naar een privé- of loopbackadres wijst.
var errPrivateAddress = errors.New("forge: de naam wijst naar een privé- of loopbackadres")

// guardPrivate geeft een kopie van client die bij het verbinden het adres controleert waar de naam
// werkelijk naartoe wijst. IsPrivateHost ziet een naam niet; zonder deze controle kan een naam die naar
// 127.0.0.1 of het eigen netwerk wijst de app blind laten vragen. De controle zit in de dial zelf: het
// adres dat gecontroleerd is, is ook het adres waarmee verbonden wordt, dus DNS-rebinding tussen
// controle en verbinding kan niet. allow mag een host alsnog toestaan. Een client met een eigen
// Transport die geen *http.Transport is (tests), blijft zoals hij is.
func guardPrivate(client *http.Client, allow func(host string) bool) *http.Client {
	if allow == nil {
		return guardPrivateCtx(client, nil)
	}

	return guardPrivateCtx(client, func(_ context.Context, host string) bool { return allow(host) })
}

// guardPrivateCtx is guardPrivate waarbij allow ook de context van het verzoek krijgt: downloadClient laat zo alleen de host
// van het eerste verzoek naar een privé-adres wijzen.
func guardPrivateCtx(client *http.Client, allow func(ctx context.Context, host string) bool) *http.Client {
	if client == nil {
		client = http.DefaultClient
	}

	var transport *http.Transport
	switch base := client.Transport.(type) {
	case nil:
		transport = http.DefaultTransport.(*http.Transport).Clone()
	case *http.Transport:
		transport = base.Clone()
	default:
		return client
	}

	dialer := &net.Dialer{Timeout: probeTimeout}
	transport.DisableKeepAlives = true
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}

		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}

		permitted := allow != nil && allow(ctx, host)
		var last error
		for _, addr := range addrs {
			if !permitted && IsPrivateHost(addr.IP.String()) {
				last = errPrivateAddress

				continue
			}

			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(addr.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		if last == nil {
			last = errPrivateAddress
		}

		return nil, last
	}

	copied := *client
	copied.Transport = transport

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
