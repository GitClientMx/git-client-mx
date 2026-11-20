package services

import (
	"context"
	"errors"
	"strings"

	"git-client-mx/internal/forge"
)

// ReleasePageInfo is de release bij een tag zoals de forge hem toont, voor wie een release volgt.
type ReleasePageInfo struct {
	// Found: de forge heeft een release bij deze tag. Zonder is de rest leeg: hij komt misschien nog
	// (een workflow maakt hem na de tag), of er is nooit een.
	Found bool `json:"found"`
	// URL is de pagina op de forge.
	URL  string `json:"url"`
	Name string `json:"name"`
	// Assets is hoeveel bestanden er bij staan (zonder de broncode die de forge zelf maakt).
	Assets     int  `json:"assets"`
	Draft      bool `json:"draft"`
	Prerelease bool `json:"prerelease"`
}

// maxTagName is de langste tagnaam die ReleasePage aanneemt.
const maxTagName = 200

// ReleasePage zoekt bij de forge achter de remote van root de release bij tag: bestaat hij al, en hoeveel
// bestanden zitten erbij. Dat volgt wat de workflow van de repository na een tag doet; de app
// maakt zelf geen release bij de forge. Zonder forge die de app kent, of als de forge geen antwoord
// geeft (verbinding, rate limit, geen toegang), is Found onwaar en is er geen fout: de volgende
// vraag probeert het opnieuw.
func (s *ForgeService) ReleasePage(ctx context.Context, root, tag string) (ReleasePageInfo, error) {
	if err := s.workspace.require(root); err != nil {
		return ReleasePageInfo{}, err
	}
	if tag == "" || len(tag) > maxTagName || strings.HasPrefix(tag, "-") || strings.ContainsFunc(tag, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return ReleasePageInfo{}, invalidArgument("not a tag name")
	}

	target := s.target(ctx, root)
	if target == nil {
		return ReleasePageInfo{}, nil
	}
	finder, ok := target.adapter.(forge.ReleaseFinder)
	if !ok {
		return ReleasePageInfo{}, nil
	}

	s.mu.Lock()
	blocked := s.now().Before(target.blocked)
	s.mu.Unlock()
	if blocked {
		return ReleasePageInfo{}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, ciTimeout)
	defer cancel()

	page, found, err := finder.FindRelease(ctx, tag)

	var limit *forge.RateLimitError
	switch {
	case errors.As(err, &limit):
		s.mu.Lock()
		target.blocked = limit.Until
		s.mu.Unlock()

		return ReleasePageInfo{}, nil
	case errors.Is(err, forge.ErrNoAccess):
		s.mu.Lock()
		target.blocked = s.now().Add(noAccessWait)
		s.mu.Unlock()

		return ReleasePageInfo{}, nil
	case err != nil || !found:
		return ReleasePageInfo{}, nil
	}

	return ReleasePageInfo{Found: true, URL: page.URL, Name: page.Name, Assets: page.Assets, Draft: page.Draft, Prerelease: page.Prerelease}, nil
}
