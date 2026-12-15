package services

import (
	"context"

	"git-client-mx/internal/git"
)

// ConfigTrustStore bewaart per repository de vingerafdruk van de risicovolle config die de gebruiker vertrouwt;
// zie settings.Store.
type ConfigTrustStore interface {
	ConfigTrust(repository string) (string, error)
	SetConfigTrust(repository, fingerprint string) error
}

// RiskyConfig is een instelling in de eigen config van de repository waarmee git een programma start.
type RiskyConfig = git.RiskyConfig

// SetConfigTrustStore zet waar het vertrouwen blijft. Zonder store vertrouwt de app een repository met risicovolle
// config niet, en onthoudt hij niets.
func (w *Workspace) SetConfigTrustStore(store ConfigTrustStore) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.configTrust = store
}

// untrustedConfig geeft de risicovolle instellingen in de eigen config van root, als de gebruiker die set niet
// vertrouwt; leeg als er geen zijn of als hij ze vertrouwt. Een repository die zijn eigen .git meebrengt (zip,
// gedeelde schijf) kan zo een programma laten starten zodra de app git aanroept, vooral bij vanzelf ophalen.
func (w *Workspace) untrustedConfig(ctx context.Context, root string) ([]RiskyConfig, error) {
	risky, err := w.git.RiskyConfig(ctx, root)
	if err != nil || len(risky) == 0 {
		return nil, err
	}

	w.mu.Lock()
	store := w.configTrust
	w.mu.Unlock()

	if store != nil {
		trusted, err := store.ConfigTrust(root)
		if err == nil && trusted == git.RiskyConfigFingerprint(risky) {
			return nil, nil
		}
	}

	return risky, nil
}

// signingContext geeft ctx waarin git handtekeningen alleen controleert met de programma's uit de globale config, zolang de gebruiker de
// risicovolle instellingen in de config van de repository niet vertrouwt (of dat niet te bepalen is). Zo start een repository die zijn eigen
// .git meebrengt geen gpg.program of gpg.ssh.program, alleen omdat de geschiedenis in beeld komt. Na TrustConfig geldt de eigen config weer.
func (w *Workspace) signingContext(ctx context.Context, root string) context.Context {
	if risks, err := w.untrustedConfig(ctx, root); err == nil && len(risks) == 0 {
		return ctx
	}

	return git.WithSigningArgs(ctx, w.git.GlobalSigningArgs(ctx))
}

// ConfigRisks geeft de risicovolle instellingen in de eigen config van de repository die de gebruiker nog niet
// vertrouwt; leeg als alles in orde is. De frontend toont ze als waarschuwing met de keuze TrustConfig.
func (s *RepositoryService) ConfigRisks(ctx context.Context, root string) ([]RiskyConfig, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	risks, err := s.workspace.untrustedConfig(ctx, root)
	if risks == nil {
		risks = []RiskyConfig{}
	}

	return risks, toError(err)
}

// TrustConfig vertrouwt de risicovolle instellingen zoals ze nu in de config van de repository staan. Verandert die
// set later, dan vraagt de app het opnieuw.
func (s *RepositoryService) TrustConfig(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	risky, err := s.workspace.git.RiskyConfig(ctx, root)
	if err != nil {
		return toError(err)
	}

	s.workspace.mu.Lock()
	store := s.workspace.configTrust
	s.workspace.mu.Unlock()
	if store == nil {
		return &Error{Code: CodeUnsupported}
	}

	return toError(store.SetConfigTrust(root, git.RiskyConfigFingerprint(risky)))
}
