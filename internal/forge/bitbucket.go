package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

// bitbucketAPI is de API van Bitbucket Cloud.
const bitbucketAPI = "https://api.bitbucket.org/2.0"

// BitbucketAdapter praat met Bitbucket Cloud. De CI-status zijn de commit statuses, waarin Bitbucket
// Pipelines en externe CI samen staan; de pull requests staan in bitbucket_requests.go.
type BitbucketAdapter struct {
	Client *Client
	// API is https://api.bitbucket.org/2.0.
	API string
	// Owner is de workspace, Repo de slug van de repository.
	Owner string
	Repo  string
}

// CIStatus combineert de statussen van sha: de eerste honderd, ruim meer dan een commit er krijgt.
func (b *BitbucketAdapter) CIStatus(ctx context.Context, sha string) (CIState, error) {
	target := fmt.Sprintf("%s/repositories/%s/%s/commit/%s/statuses?pagelen=100",
		b.API, url.PathEscape(b.Owner), url.PathEscape(b.Repo), url.PathEscape(sha))

	var page struct {
		Values []struct {
			State string `json:"state"`
		} `json:"values"`
	}
	if err := b.Client.getJSON(ctx, target, nil, &page); err != nil {
		if errors.Is(err, errNotFound) {
			return CINone, nil
		}
		return CINone, err
	}

	states := make([]CIState, 0, len(page.Values))
	for _, status := range page.Values {
		states = append(states, bitbucketStatus(status.State))
	}

	return combine(states...), nil
}

func bitbucketStatus(state string) CIState {
	switch state {
	case "SUCCESSFUL":
		return CIPassed
	case "FAILED":
		return CIFailed
	case "INPROGRESS":
		return CIRunning
	default:
		// STOPPED: geen oordeel.
		return CINone
	}
}
