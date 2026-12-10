package forge

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// azureHost is de host van Azure DevOps Services; organisaties van vroeger hebben org.visualstudio.com.
	azureHost = "dev.azure.com"
	// azureVersion is de versie van de REST-API.
	azureVersion = "7.1"
	// azureBuildCount is hoeveel van de nieuwste builds de app bekijkt; de API kan niet op commit filteren.
	azureBuildCount = 200
	// azureBuildTTL is hoe lang de adapter die lijst deelt tussen de commits die tegelijk gevraagd worden.
	azureBuildTTL = 15 * time.Second
)

// AzureAdapter praat met Azure DevOps, voor één repository. De CI-status zijn de builds van Azure Pipelines
// samen met de commit statuses van externe CI.
type AzureAdapter struct {
	Client *Client
	// API is de organisatie: https://dev.azure.com/org, of https://org.visualstudio.com.
	API     string
	Project string
	Repo    string

	mu      sync.Mutex
	repoID  string
	builds  []azureBuild
	fetched time.Time
	// refused: het token mag de builds niet lezen. Het geldt even lang als de lijst.
	refused error
}

type azureBuild struct {
	ID           int       `json:"id"`
	Number       string    `json:"buildNumber"`
	Reason       string    `json:"reason"`
	SourceBranch string    `json:"sourceBranch"`
	Queued       time.Time `json:"queueTime"`
	Links        struct {
		Web struct {
			Href string `json:"href"`
		} `json:"web"`
	} `json:"_links"`
	Status        string `json:"status"`
	Result        string `json:"result"`
	SourceVersion string `json:"sourceVersion"`
	Definition    struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"definition"`
	// TriggerInfo noemt bij een build van een pull request de commit van de branch; SourceVersion is daar
	// de proefmerge.
	TriggerInfo map[string]string `json:"triggerInfo"`
}

// newAzureAdapter leest organisatie, project en repository uit een van de vormen van een Azure-remote:
// org/project/_git/repo (ook voor ssh, zie webPath), en bij visualstudio.com project/_git/repo, eventueel
// na DefaultCollection. Zonder project (org/_git/repo) heet het project als de repository.
func newAzureAdapter(remote Remote, client *Client) (*AzureAdapter, error) {
	parts := strings.Split(remote.Path, "/")
	api := "https://" + remote.Host

	switch {
	case remote.Host != azureHost:
		if strings.EqualFold(parts[0], "DefaultCollection") {
			parts = parts[1:]
		}
	default:
		api += "/" + url.PathEscape(parts[0])
		parts = parts[1:]
	}

	if len(parts) == 2 && parts[0] == "_git" {
		parts = []string{parts[1], "_git", parts[1]}
	}
	if len(parts) != 3 || parts[1] != "_git" {
		return nil, ErrUnsupported
	}

	return &AzureAdapter{Client: client, API: api, Project: parts[0], Repo: parts[2]}, nil
}

// CIStatus combineert de builds en de commit statuses van sha.
func (a *AzureAdapter) CIStatus(ctx context.Context, sha string) (CIState, error) {
	builds, repoID, err := a.recentBuilds(ctx)
	// Zonder het recht op builds blijven de commit statuses over.
	blind := errors.Is(err, ErrNoAccess) && repoID != ""
	if err != nil && !blind {
		if errors.Is(err, errNotFound) {
			return CINone, nil
		}
		return CINone, err
	}

	var page struct {
		Value []struct {
			State string `json:"state"`
		} `json:"value"`
	}
	if err := a.Client.getJSON(ctx, a.statuses(repoID, sha), nil, &page); err != nil && !errors.Is(err, errNotFound) {
		return CINone, err
	}

	var states []CIState
	for _, status := range page.Value {
		states = append(states, azureStatus(status.State))
	}

	for _, build := range latestBuilds(builds, sha) {
		states = append(states, azureBuildState(build.Status, build.Result))
	}

	state := combine(states...)
	if blind && state == CIPassed {
		// Een gefaalde pipeline is niet te zien, dus is geslaagd niet te zeggen.
		return CINone, nil
	}

	return state, nil
}

// latestBuilds geeft de builds van sha die tellen. De lijst is van nieuw naar oud: per pipeline en branch alleen de
// laatste. Een pull request heeft een eigen branch (refs/pull/…), dus zijn build verbergt die van de push niet.
func latestBuilds(builds []azureBuild, sha string) []azureBuild {
	type run struct {
		pipeline int
		branch   string
	}

	seen := map[run]bool{}
	var latest []azureBuild
	for _, build := range builds {
		key := run{build.Definition.ID, build.SourceBranch}
		if !build.builds(sha) || seen[key] {
			continue
		}
		seen[key] = true
		latest = append(latest, build)
	}

	return latest
}

func (a *AzureAdapter) repositories() string {
	return a.API + "/" + url.PathEscape(a.Project) + "/_apis/git/repositories"
}

// statuses is het adres van de commit statuses van sha, per context alleen de laatste.
func (a *AzureAdapter) statuses(repoID, sha string) string {
	return a.repositories() + "/" + url.PathEscape(repoID) + "/commits/" + url.PathEscape(sha) +
		"/statuses?latestOnly=true&api-version=" + azureVersion
}

// recentBuilds geeft de nieuwste builds van de repository en het id ervan, dat de builds-API wil. Mag het token de
// builds niet lezen, dan is het ErrNoAccess met het id erbij.
func (a *AzureAdapter) recentBuilds(ctx context.Context) ([]azureBuild, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.repoID == "" {
		var repository struct {
			ID string `json:"id"`
		}
		target := a.repositories() + "/" + url.PathEscape(a.Repo) + "?api-version=" + azureVersion
		if err := a.Client.getJSON(ctx, target, nil, &repository); err != nil {
			return nil, "", err
		}
		a.repoID = repository.ID
	}

	if !a.fetched.IsZero() && a.Client.clock().Sub(a.fetched) < azureBuildTTL {
		return a.builds, a.repoID, a.refused
	}

	query := url.Values{
		"repositoryId":   {a.repoID},
		"repositoryType": {"TfsGit"},
		"queryOrder":     {"queueTimeDescending"},
		"$top":           {strconv.Itoa(azureBuildCount)},
		"api-version":    {azureVersion},
	}
	var page struct {
		Value []azureBuild `json:"value"`
	}
	target := a.API + "/" + url.PathEscape(a.Project) + "/_apis/build/builds?" + query.Encode()
	err := a.Client.getJSON(optionalScope(ctx), target, nil, &page)
	if err != nil && !errors.Is(err, ErrNoAccess) {
		return nil, "", err
	}
	a.builds, a.fetched, a.refused = page.Value, a.Client.clock(), err

	return a.builds, a.repoID, a.refused
}

func azureStatus(state string) CIState {
	switch state {
	case "succeeded":
		return CIPassed
	case "failed", "error":
		return CIFailed
	case "pending":
		return CIRunning
	default:
		return CINone
	}
}

func azureBuildState(status, result string) CIState {
	if status != "completed" {
		return CIRunning
	}

	switch result {
	case "succeeded":
		return CIPassed
	case "failed", "partiallySucceeded":
		return CIFailed
	default:
		// canceled: geen oordeel.
		return CINone
	}
}
