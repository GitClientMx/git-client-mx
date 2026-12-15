// Package wails registreert de events uit package events bij Wails, met het type van hun data. main laadt dit package; meer
// doet het niet.
//
// Elke regel roept application.RegisterEvent rechtstreeks aan, met een constante naam en een concreet type. Dat moet zo
// blijven: `wails3 generate bindings` leest deze broncode om de getypeerde events voor de frontend te maken
// (frontend/bindings/events), en ziet een lus of een eigen generieke functie niet.
//
// De registratie staat niet in package events zelf, omdat ze de types van de services en de assistent nodig heeft, en die
// packages gebruiken package events voor de namen.
package wails

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"git-client-mx/internal/assistant"
	"git-client-mx/internal/events"
	"git-client-mx/internal/services"
)

func init() {
	application.RegisterEvent[string](events.NameRepositoryChanged)
	application.RegisterEvent[events.SyncProgress](events.NameSyncProgress)
	application.RegisterEvent[events.ForgeChanged](events.NameForgeChanged)
	application.RegisterEvent[events.GroupFetchProgress](events.NameGroupFetch)
	application.RegisterEvent[events.AskpassRequest](events.NameAskpass)
	application.RegisterEvent[events.ConfirmRequest](events.NameMCPConfirm)
	application.RegisterEvent[string](events.NameMCPConfirmClosed)
	application.RegisterEvent[events.ShowRequest](events.NameMCPShow)
	application.RegisterEvent[events.LastCall](events.NameMCPActivity)
	application.RegisterEvent[assistant.Event](events.NameAssistant)
	application.RegisterEvent[string](events.NameWorktreeStatus)
	application.RegisterEvent[events.TerminalOutput](events.NameTerminalOutput)
	application.RegisterEvent[events.TerminalExit](events.NameTerminalExited)
	application.RegisterEvent[services.TerminalPrompt](events.NameTerminalPrompt)
	application.RegisterEvent[string](events.NameMergeQueue)
	application.RegisterEvent[string](events.NameSemanticConflicts)
	application.RegisterEvent[string](events.NameAttentionOpen)
	application.RegisterEvent[string](events.NameTrayAction)
	application.RegisterEvent[services.ScheduleRecord](events.NameScheduleStarted)
	application.RegisterEvent[string](events.NameLaunchOpen)
	application.RegisterEvent[services.BisectRunEvent](events.NameBisectRun)
	application.RegisterEvent[string](events.NameBisectRepro)
	application.RegisterEvent[string](events.NameMutationCheck)
	application.RegisterEvent[events.FileChanged](events.NameFileChanged)
	application.RegisterEvent[string](events.NameNotesSuggested)
}
