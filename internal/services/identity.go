package services

import (
	"context"
	"os"
	"strings"
	"unicode/utf8"
)

// Identity is de naam en het e-mailadres in commits: user.name en user.email.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// IdentityInfo is de identiteit van de gebruiker, globaal en in een repository.
type IdentityInfo struct {
	// Global staat in de globale config (~/.gitconfig).
	Global Identity `json:"global"`
	// Local staat in de config van de repository; leeg zonder repository.
	Local Identity `json:"local"`
	// Effective is wat git in de repository (of daarbuiten) echt gebruikt, ook uit een includeIf of
	// de systeemconfig.
	Effective Identity `json:"effective"`
	// NameScope en EmailScope zeggen waar Effective vandaan komt: "global", "local", "system", …;
	// leeg als het nergens staat.
	NameScope  string `json:"nameScope"`
	EmailScope string `json:"emailScope"`
}

// IdentityScope is waar een identiteit komt te staan.
type IdentityScope string

// De scopes.
const (
	IdentityGlobal IdentityScope = "global"
	IdentityLocal  IdentityScope = "local"
)

// maxIdentity is ruim voor elke naam of elk e-mailadres.
const maxIdentity = 200

// IdentityService leest en zet user.name en user.email.
type IdentityService struct {
	workspace *Workspace
}

// NewIdentityService maakt een IdentityService.
func NewIdentityService(workspace *Workspace) *IdentityService {
	return &IdentityService{workspace: workspace}
}

// Identity geeft de identiteit; met een root (een open repository) ook die van de repository en
// wat git daar gebruikt, anders wat git buiten een repository gebruikt.
func (s *IdentityService) Identity(ctx context.Context, root string) (IdentityInfo, error) {
	dir := os.TempDir()
	if root != "" {
		if err := s.workspace.require(root); err != nil {
			return IdentityInfo{}, err
		}
		dir = root
	}

	runner := s.workspace.git
	var info IdentityInfo
	var err error

	read := func(target *string, scope, key string) {
		if err == nil {
			*target, err = runner.ScopedConfig(ctx, dir, scope, key)
		}
	}
	read(&info.Global.Name, "global", "user.name")
	read(&info.Global.Email, "global", "user.email")
	if root != "" {
		read(&info.Local.Name, "local", "user.name")
		read(&info.Local.Email, "local", "user.email")
	}
	if err != nil {
		return IdentityInfo{}, toError(err)
	}

	name, err := runner.IdentityKey(ctx, dir, "user.name")
	if err != nil {
		return IdentityInfo{}, toError(err)
	}
	email, err := runner.IdentityKey(ctx, dir, "user.email")
	if err != nil {
		return IdentityInfo{}, toError(err)
	}
	info.Effective = Identity{Name: name.Value, Email: email.Value}
	info.NameScope = name.Scope
	info.EmailScope = email.Scope

	return info, nil
}

// SetIdentity zet naam en e-mailadres globaal, of in de repository root. In een repository
// halen een lege naam en een leeg adres de eigen identiteit weg, zodat de globale weer geldt;
// globaal zijn ze allebei nodig.
func (s *IdentityService) SetIdentity(ctx context.Context, root string, scope IdentityScope, identity Identity) (IdentityInfo, error) {
	name := strings.TrimSpace(identity.Name)
	email := strings.TrimSpace(identity.Email)

	dir := os.TempDir()
	switch scope {
	case IdentityGlobal:
		if name == "" || email == "" {
			return IdentityInfo{}, invalidArgument("a name and an email address are both needed")
		}
	case IdentityLocal:
		if err := s.workspace.require(root); err != nil {
			return IdentityInfo{}, err
		}
		dir = root
		if (name == "") != (email == "") {
			return IdentityInfo{}, invalidArgument("give both a name and an email address, or neither to use the global ones")
		}
	default:
		return IdentityInfo{}, invalidArgument("unknown scope")
	}

	if err := validIdentity(name, email); err != nil {
		return IdentityInfo{}, err
	}

	runner := s.workspace.git
	if err := runner.SetScopedConfig(ctx, dir, string(scope), "user.name", name); err != nil {
		return IdentityInfo{}, toError(err)
	}
	if err := runner.SetScopedConfig(ctx, dir, string(scope), "user.email", email); err != nil {
		return IdentityInfo{}, toError(err)
	}

	if scope == IdentityGlobal {
		root = ""
	}

	return s.Identity(ctx, root)
}

// validIdentity weigert wat git niet in een commit kan zetten: regeleinden en punthaken (die
// staan om het adres heen), en een adres zonder @.
func validIdentity(name, email string) error {
	if len(name) > maxIdentity || len(email) > maxIdentity || !utf8.ValidString(name) || !utf8.ValidString(email) {
		return invalidArgument("the name or email address is too long")
	}
	if strings.ContainsAny(name, "<>\r\n\x00") {
		return invalidArgument("a name cannot contain '<', '>' or a line break")
	}
	if email != "" && (strings.ContainsAny(email, "<> \t\r\n\x00") || !strings.Contains(email, "@")) {
		return invalidArgument("this is not an email address")
	}

	return nil
}
