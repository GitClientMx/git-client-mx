package events

// De data van de events die alleen een tekst meegeven. Het type zegt wat die tekst is, zodat een root niet voor het pad van
// een worktree kan doorgaan. Naar de frontend gaat het als een gewone string.

// Root is de root van een geopende repository.
type Root string

// MainPath is het pad van de hoofdwerkmap van een repository: de werkmap waar zijn worktrees bij horen.
type MainPath string

// WorktreePath is het pad van een worktree van een agent. Bij AttentionOpenEvent mag het leeg zijn: dan ging de melding over
// de wachtrij.
type WorktreePath string

// ConfirmID is het id van een vraag aan de gebruiker om een actie van een MCP-client goed te keuren (ConfirmRequest.ID).
type ConfirmID string

// TrayActionID is het ID van een actie uit het menu van het tray-icoon (zie desktop.TrayMenu), bij een recente repository
// "open:<pad>".
type TrayActionID string

// De definities van de events: de naam met het type van de data. Versturen gaat met Emit op de definitie.
//
// Vier events staan hier niet, omdat hun data bij het domein van een service hoort en dit package die services niet kan
// importeren: services.TerminalPromptEvent, services.ScheduleStartedEvent, services.BisectRunChangedEvent en
// assistant.FrontendEvent.
var (
	// RepositoryChangedEvent: zie NameRepositoryChanged.
	RepositoryChangedEvent = Define[Root](NameRepositoryChanged)
	// SyncProgressEvent: zie NameSyncProgress.
	SyncProgressEvent = Define[SyncProgress](NameSyncProgress)
	// ForgeChangedEvent: zie NameForgeChanged.
	ForgeChangedEvent = Define[ForgeChanged](NameForgeChanged)
	// GroupFetchProgressEvent: zie NameGroupFetchProgress.
	GroupFetchProgressEvent = Define[GroupFetchProgress](NameGroupFetchProgress)
	// AskpassRequestEvent: zie NameAskpassRequest.
	AskpassRequestEvent = Define[AskpassRequest](NameAskpassRequest)
	// MCPConfirmEvent: zie NameMCPConfirm.
	MCPConfirmEvent = Define[ConfirmRequest](NameMCPConfirm)
	// MCPConfirmClosedEvent: zie NameMCPConfirmClosed.
	MCPConfirmClosedEvent = Define[ConfirmID](NameMCPConfirmClosed)
	// MCPShowEvent: zie NameMCPShow.
	MCPShowEvent = Define[ShowRequest](NameMCPShow)
	// MCPActivityEvent: zie NameMCPActivity.
	MCPActivityEvent = Define[LastCall](NameMCPActivity)
	// WorktreeStatusEvent: zie NameWorktreeStatus.
	WorktreeStatusEvent = Define[WorktreePath](NameWorktreeStatus)
	// AgentRoundChangedEvent: zie NameAgentRoundChanged.
	AgentRoundChangedEvent = Define[WorktreePath](NameAgentRoundChanged)
	// AppErrorChangedEvent: zie NameAppErrorChanged.
	AppErrorChangedEvent = Define[WorktreePath](NameAppErrorChanged)
	// PointedElementChangedEvent: zie NamePointedElementChanged.
	PointedElementChangedEvent = Define[WorktreePath](NamePointedElementChanged)
	// TerminalOutputEvent: zie NameTerminalOutput.
	TerminalOutputEvent = Define[TerminalOutput](NameTerminalOutput)
	// TerminalExitedEvent: zie NameTerminalExited.
	TerminalExitedEvent = Define[TerminalExit](NameTerminalExited)
	// MergeQueueChangedEvent: zie NameMergeQueueChanged.
	MergeQueueChangedEvent = Define[MainPath](NameMergeQueueChanged)
	// SemanticConflictsChangedEvent: zie NameSemanticConflictsChanged.
	SemanticConflictsChangedEvent = Define[MainPath](NameSemanticConflictsChanged)
	// AttentionOpenEvent: zie NameAttentionOpen.
	AttentionOpenEvent = Define[WorktreePath](NameAttentionOpen)
	// QuestionShowEvent: zie NameQuestionShow.
	QuestionShowEvent = Define[WorktreePath](NameQuestionShow)
	// TrayActionEvent: zie NameTrayAction.
	TrayActionEvent = Define[TrayActionID](NameTrayAction)
	// LaunchOpenEvent: zie NameLaunchOpen. Zonder data: het pad gaat nooit door het event.
	LaunchOpenEvent = DefineSignal(NameLaunchOpen)

	// ScaffoldProgressEvent: zie NameScaffoldProgress.
	ScaffoldProgressEvent = Define[ScaffoldProgress](NameScaffoldProgress)
	// BisectReproChangedEvent: zie NameBisectReproChanged.
	BisectReproChangedEvent = Define[Root](NameBisectReproChanged)
	// MutationCheckChangedEvent: zie NameMutationCheckChanged.
	MutationCheckChangedEvent = Define[Root](NameMutationCheckChanged)
	// BrowseFileChangedEvent: zie NameBrowseFileChanged.
	BrowseFileChangedEvent = Define[FileChanged](NameBrowseFileChanged)
	// NoteSuggestedEvent: zie NameNoteSuggested.
	NoteSuggestedEvent = Define[Root](NameNoteSuggested)
	// SettingsQuarantinedEvent: zie NameSettingsQuarantined. Zonder data: de tekst komt via SettingsWarningService.Take.
	SettingsQuarantinedEvent = DefineSignal(NameSettingsQuarantined)
)
