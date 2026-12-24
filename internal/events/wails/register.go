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
	application.RegisterEvent[events.Root](events.NameRepositoryChanged)
	application.RegisterEvent[events.SyncProgress](events.NameSyncProgress)
	application.RegisterEvent[events.ForgeChanged](events.NameForgeChanged)
	application.RegisterEvent[events.GroupFetchProgress](events.NameGroupFetchProgress)
	application.RegisterEvent[events.AskpassRequest](events.NameAskpassRequest)
	application.RegisterEvent[events.ConfirmRequest](events.NameMCPConfirm)
	application.RegisterEvent[events.ConfirmID](events.NameMCPConfirmClosed)
	application.RegisterEvent[events.ShowRequest](events.NameMCPShow)
	application.RegisterEvent[events.LastCall](events.NameMCPActivity)
	application.RegisterEvent[assistant.Event](events.NameAssistantEvent)
	application.RegisterEvent[events.WorktreePath](events.NameWorktreeStatus)
	application.RegisterEvent[events.WorktreePath](events.NameAgentRoundChanged)
	application.RegisterEvent[events.WorktreePath](events.NameAppErrorChanged)
	application.RegisterEvent[events.WorktreePath](events.NamePointedElementChanged)
	application.RegisterEvent[events.TerminalOutput](events.NameTerminalOutput)
	application.RegisterEvent[events.TerminalExit](events.NameTerminalExited)
	application.RegisterEvent[services.TerminalPrompt](events.NameTerminalPrompt)
	application.RegisterEvent[events.MainPath](events.NameMergeQueueChanged)
	application.RegisterEvent[events.MainPath](events.NameSemanticConflictsChanged)
	application.RegisterEvent[events.WorktreePath](events.NameAttentionOpen)
	application.RegisterEvent[events.WorktreePath](events.NameQuestionShow)
	application.RegisterEvent[events.TrayActionID](events.NameTrayAction)
	application.RegisterEvent[services.ScheduleRecord](events.NameScheduleStarted)
	application.RegisterEvent[application.Void](events.NameLaunchOpen)
	application.RegisterEvent[services.BisectRunEvent](events.NameBisectRunChanged)
	application.RegisterEvent[events.Root](events.NameBisectReproChanged)
	application.RegisterEvent[events.Root](events.NameMutationCheckChanged)
	application.RegisterEvent[events.FileChanged](events.NameBrowseFileChanged)
	application.RegisterEvent[events.Root](events.NameNoteSuggested)
	application.RegisterEvent[application.Void](events.NameSettingsQuarantined)
	application.RegisterEvent[events.ScaffoldProgress](events.NameScaffoldProgress)
}
