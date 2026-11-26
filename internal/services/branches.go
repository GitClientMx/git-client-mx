package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// BranchInfo is een lokale of remote branch.
type BranchInfo struct {
	// Name is de korte naam: "main" of "origin/main".
	Name    string `json:"name"`
	Remote  bool   `json:"remote"`
	Current bool   `json:"current"`
	Commit  string `json:"commit"`
	// Upstream is de remote branch die een lokale branch volgt; leeg als er geen is.
	Upstream string `json:"upstream"`
	// UpstreamGone betekent dat de upstream op de server verwijderd is.
	UpstreamGone bool      `json:"upstreamGone"`
	Ahead        int       `json:"ahead"`
	Behind       int       `json:"behind"`
	Subject      string    `json:"subject"`
	CommitTime   time.Time `json:"commitTime"`
	// BaseAhead en BaseBehind tellen de commits ten opzichte van HEAD: wat de branch heeft dat HEAD niet heeft, en
	// andersom. Een branch met BaseAhead nul zit helemaal in HEAD (gemerged).
	BaseAhead  int `json:"baseAhead"`
	BaseBehind int `json:"baseBehind"`
	// SameChange is waar als de branch niet gemerged is, maar elke commit die HEAD mist al onder een andere hash in
	// HEAD zit (dezelfde patch-id, na een rebase of cherry-pick; roadmap 85). Een squash-merge vindt dit niet.
	SameChange bool `json:"sameChange"`
}

const (
	// maxSameChangeBranches is bij hoeveel branches per lijst we naar dezelfde wijziging zoeken; de rest blijft
	// zonder label. Elke branch kost een paar git-processen.
	maxSameChangeBranches = 60
	// maxSameChangeCommits: een branch met meer eigen commits is geen kandidaat; die is niet zomaar opnieuw gepickt.
	maxSameChangeCommits = 50
)

// TagInfo is een tag.
type TagInfo struct {
	Name       string    `json:"name"`
	Commit     string    `json:"commit"`
	Subject    string    `json:"subject"`
	CommitTime time.Time `json:"commitTime"`
	// Annotated: een tag met bericht, geen lichte tag.
	Annotated bool `json:"annotated"`
	// Signed is het soort handtekening ("ssh", "openpgp" of "x509"), of leeg zonder. Niet
	// gecontroleerd: dat doet TagSignatures.
	Signed string `json:"signed"`
}

// BranchList is alles wat de branchesweergave toont.
type BranchList struct {
	Branches []BranchInfo `json:"branches"`
	Tags     []TagInfo    `json:"tags"`
	Remotes  []string     `json:"remotes"`
}

// BranchService toont en beheert branches.
type BranchService struct {
	workspace *Workspace
}

// NewBranchService maakt een BranchService.
func NewBranchService(workspace *Workspace) *BranchService {
	return &BranchService{workspace: workspace}
}

// List geeft de branches, tags en remotes.
func (s *BranchService) List(ctx context.Context, root string) (BranchList, error) {
	if err := s.workspace.require(root); err != nil {
		return BranchList{}, err
	}

	runner := s.workspace.git

	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return BranchList{}, toError(err)
	}
	tags, err := runner.Tags(ctx, root)
	if err != nil {
		return BranchList{}, toError(err)
	}
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return BranchList{}, toError(err)
	}

	// Zonder telling ten opzichte van HEAD staat de lijst er nog; de groepen in de weergave zijn dan minder precies.
	counts, _ := runner.AgainstHead(ctx, root)

	// Zonder HEAD (een lege repository) is er niets om mee te vergelijken; dan blijft het label weg.
	head, _ := runner.Head(ctx, root)
	sameChecked := 0

	list := BranchList{Branches: make([]BranchInfo, 0, len(branches)), Tags: make([]TagInfo, 0, len(tags)), Remotes: nonNil(remotes)}
	for _, b := range branches {
		if b.Remote && strings.HasSuffix(b.Name, "/HEAD") {
			continue
		}
		count := counts[b.Name]

		same := false
		if head.Commit != "" && !b.Current && count.Ahead > 0 && count.Ahead <= maxSameChangeCommits && sameChecked < maxSameChangeBranches {
			sameChecked++
			// Een fout (zoals een branch die intussen weg is) betekent: geen label. De lijst zelf blijft staan.
			same, _ = s.sameChange(ctx, root, head.Commit, b.Name)
		}

		list.Branches = append(list.Branches, BranchInfo{
			Name: b.Name, Remote: b.Remote, Current: b.Current, Commit: b.Commit,
			Upstream: b.Upstream, UpstreamGone: b.UpstreamGone, Ahead: b.Ahead, Behind: b.Behind,
			Subject: b.Subject, CommitTime: b.CommitTime, BaseAhead: count.Ahead, BaseBehind: count.Behind,
			SameChange: same,
		})
	}
	for _, t := range tags {
		list.Tags = append(list.Tags, TagInfo{
			Name: t.Name, Commit: t.Commit, Subject: t.Subject, CommitTime: t.CommitTime,
			Annotated: t.Annotated, Signed: string(t.Signed),
		})
	}

	return list, nil
}

// Switch wisselt naar lokale branch name. Ongecommitte wijzigingen gaan mee als dat kan; anders
// weigert git, en dan verandert er niets.
func (s *BranchService) Switch(ctx context.Context, root, name string) error {
	if err := s.requireLocal(ctx, root, name); err != nil {
		return err
	}
	s.workspace.safetySnapshot(ctx, root, SnapshotSwitch)

	return toError(s.workspace.git.Switch(ctx, root, name))
}

// CheckoutRemote wisselt naar remote branch remoteBranch ("origin/feature"). Bestaat er al een
// lokale branch met dezelfde naam ("feature"), dan wordt het die; anders komt er een nieuwe die
// de remote branch volgt. Het resultaat is de naam van de lokale branch.
func (s *BranchService) CheckoutRemote(ctx context.Context, root, remoteBranch string) (string, error) {
	list, err := s.List(ctx, root)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(list.Branches, func(b BranchInfo) bool { return b.Remote && b.Name == remoteBranch }) {
		return "", invalidArgument("unknown remote branch: " + remoteBranch)
	}

	local := ""
	for _, remote := range list.Remotes {
		if rest, ok := strings.CutPrefix(remoteBranch, remote+"/"); ok {
			local = rest
		}
	}
	if local == "" {
		return "", invalidArgument("no remote for branch: " + remoteBranch)
	}
	s.workspace.safetySnapshot(ctx, root, SnapshotSwitch)

	if slices.ContainsFunc(list.Branches, func(b BranchInfo) bool { return !b.Remote && b.Name == local }) {
		return local, toError(s.workspace.git.Switch(ctx, root, local))
	}

	return local, toError(s.workspace.git.SwitchToRemote(ctx, root, remoteBranch, local))
}

// Create maakt een nieuwe branch op startPoint (een branch of hash; leeg is HEAD), en wisselt er
// met checkout direct naartoe.
func (s *BranchService) Create(ctx context.Context, root, name, startPoint string, checkout bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if _, err := s.workspace.git.CheckBranchName(ctx, root, name); err != nil {
		return toError(err)
	}
	if startPoint != "" && !git.ValidHash(startPoint) {
		if err := s.requireBranch(ctx, root, startPoint); err != nil {
			return err
		}
	}

	return toError(s.workspace.git.CreateBranch(ctx, root, name, startPoint, checkout))
}

// Rename hernoemt lokale branch from naar to.
func (s *BranchService) Rename(ctx context.Context, root, from, to string) error {
	if err := s.requireLocal(ctx, root, from); err != nil {
		return err
	}
	if _, err := s.workspace.git.CheckBranchName(ctx, root, to); err != nil {
		return toError(err)
	}

	return toError(s.workspace.git.RenameBranch(ctx, root, from, to))
}

// Delete verwijdert lokale branch name. Zonder force alleen als de commits ervan ook elders staan
// (HEAD of de upstream); anders is de fout not_merged, en kan de frontend om bevestiging vragen.
func (s *BranchService) Delete(ctx context.Context, root, name string, force bool) error {
	if err := s.requireLocal(ctx, root, name); err != nil {
		return err
	}

	// Om ongedaan te kunnen maken: waar de branch stond en wat hij volgde.
	var deleted git.Branch
	if branches, err := s.workspace.git.Branches(ctx, root); err == nil {
		for _, b := range branches {
			if !b.Remote && b.Name == name {
				deleted = b
			}
		}
	}

	if err := s.workspace.git.DeleteBranch(ctx, root, name, force); err != nil {
		return toError(err)
	}

	if deleted.Commit != "" {
		s.workspace.record(ctx, root, undoRecord{
			Kind:     UndoDeleteBranch,
			Title:    "Deleted branch \"" + name + "\"",
			Name:     name,
			Hash:     deleted.Commit,
			Upstream: deleted.Upstream,
		})
	}

	return nil
}

// DeleteRemote verwijdert branch name op remote, met git push --delete; de remote-tracking branch (remote/name) gaat
// mee weg. Alleen een branch die de app als remote/name kent.
func (s *BranchService) DeleteRemote(ctx context.Context, root, remote, name string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	runner := s.workspace.git
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !slices.Contains(remotes, remote) {
		return invalidArgument("unknown remote: " + remote)
	}
	if err := s.requireMatching(ctx, root, remote+"/"+name, func(b git.Branch) bool { return b.Remote }); err != nil {
		return err
	}

	return toError(runner.DeleteRemoteBranch(ctx, root, remote, name))
}

// requireLocal controleert dat name een bestaande lokale branch is. Zo komt er nooit iets anders
// bij git terecht dan een naam die git zelf eerder gaf.
func (s *BranchService) requireLocal(ctx context.Context, root, name string) error {
	return s.requireMatching(ctx, root, name, func(b git.Branch) bool { return !b.Remote })
}

func (s *BranchService) requireBranch(ctx context.Context, root, name string) error {
	return s.requireMatching(ctx, root, name, func(git.Branch) bool { return true })
}

func (s *BranchService) requireMatching(ctx context.Context, root, name string, match func(git.Branch) bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	branches, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return toError(err)
	}
	for _, b := range branches {
		if b.Name == name && match(b) {
			return nil
		}
	}

	return invalidArgument("unknown branch: " + name)
}
