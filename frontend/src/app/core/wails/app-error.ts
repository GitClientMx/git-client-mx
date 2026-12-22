/**
 * Foutcodes van de Go-services (internal/services/errors.go en internal/assistant/service.go), plus `unknown` voor alles wat
 * niet van een service komt, zoals een netwerkfout van de runtime.
 */
export type ErrorCode =
  | 'invalid_argument'
  | 'unknown_revision'
  | 'git_not_found'
  | 'not_found'
  | 'folder_removed'
  | 'not_repository'
  | 'not_open'
  | 'nothing_to_commit'
  | 'invalid_branch_name'
  | 'not_merged'
  | 'no_upstream'
  | 'no_remote'
  | 'detached'
  | 'needs_strategy'
  | 'push_rejected'
  | 'stale_push'
  | 'push_elsewhere'
  | 'tag_on_remote'
  | 'tag_rejected'
  | 'conflict'
  | 'busy'
  | 'stale_diff'
  | 'stale_file'
  | 'partial_not_supported'
  | 'operation_in_progress'
  | 'no_operation'
  | 'empty_step'
  | 'not_in_history'
  | 'rebase_merge'
  | 'rebase_too_long'
  | 'rebase_stale'
  | 'pushed_commits'
  | 'not_conflicted'
  | 'markers_remaining'
  | 'local_changes'
  | 'nothing_to_stash'
  | 'stash_needs_staged'
  | 'stale_stash'
  | 'invalid_regex'
  | 'undo_blocked'
  | 'redo_blocked'
  | 'snapshot_conflict'
  | 'invalid_tag_name'
  | 'auth_failed'
  | 'no_identity'
  | 'key_exists'
  | 'invalid_key_name'
  | 'signing_passphrase'
  | 'signing_program'
  | 'signing_key_missing'
  | 'signing_failed'
  | 'signing_gpg'
  | 'host_unknown'
  | 'remote_not_found'
  | 'remote_unreachable'
  | 'destination_exists'
  | 'already_repository'
  | 'invalid_folder_name'
  | 'health_stale'
  | 'unsafe_url'
  | 'lfs_missing'
  | 'lfs_locks_failed'
  | 'lfs_unlock_uncommitted'
  | 'lfs_unlock_refused'
  | 'lfs_push_failed'
  | 'worktree_locked'
  | 'worktree_dirty'
  | 'worktree_exists'
  | 'invalid_worktree_name'
  | 'claude_not_found'
  | 'agent_not_found'
  | 'claude_desktop_not_found'
  | 'editor_not_found'
  | 'tool_not_found'
  | 'tool_failed'
  | 'claude_script'
  | 'nothing_to_merge'
  | 'merge_adds_nothing'
  | 'squash_conflict'
  | 'submodule_refused'
  | 'lfs_refused'
  | 'queue_not_ready'
  | 'queue_stale'
  | 'queue_adversary'
  | 'no_queue_feedback'
  | 'no_ci_failure'
  | 'split_mismatch'
  | 'rewind_head_moved'
  | 'green_published'
  | 'task_queue_full'
  | 'routine_blocked'
  | 'parent_not_merged'
  | 'commit_hook_failed'
  | 'patch_too_large'
  | 'patch_does_not_apply'
  | 'forge_unsupported'
  | 'forge_no_token'
  | 'forge_no_access'
  | 'forge_request_exists'
  | 'forge_rejected'
  | 'git_failed'
  | 'unsupported'
  | 'aborted'
  | 'cancelled'
  | 'internal'
  | 'in_use'
  | 'assistant_no_key'
  | 'assistant_key_shape'
  | 'assistant_key_rejected'
  | 'assistant_busy'
  | 'assistant_no_conversation'
  | 'assistant_empty'
  | 'assistant_restore_failed'
  | 'assistant_nothing_staged'
  | 'assistant_no_sources'
  | 'assistant_no_story_commits'
  | 'assistant_no_tour'
  | 'assistant_no_handover_summary'
  | 'assistant_problem'
  | 'assistant_local_problem'
  | 'assistant_local_endpoint'
  | 'assistant_cloud_problem'
  | 'assistant_cloud_setup'
  | 'assistant_no_conflicts'
  | 'assistant_confirm_required'
  | 'assistant_no_preview'
  | 'assistant_nothing_selected'
  | 'assistant_invalid_split'
  | 'assistant_invalid_spec'
  | 'assistant_invalid_brief'
  | 'assistant_invalid_tasks'
  | 'assistant_nothing_to_split'
  | 'assistant_split_too_large'
  | 'assistant_declined'
  | 'update_failed'
  | 'update_checksum'
  | 'update_signature'
  | 'update_busy'
  | 'update_no_installer'
  | 'voice_not_installed'
  | 'voice_download'
  | 'voice_checksum'
  | 'voice_busy'
  | 'voice_failed'
  | 'unknown';

const KNOWN_CODES: readonly ErrorCode[] = [
  'invalid_argument',
  'unknown_revision',
  'git_not_found',
  'not_found',
  'folder_removed',
  'not_repository',
  'not_open',
  'nothing_to_commit',
  'invalid_branch_name',
  'not_merged',
  'no_upstream',
  'no_remote',
  'detached',
  'needs_strategy',
  'push_rejected',
  'stale_push',
  'push_elsewhere',
  'tag_on_remote',
  'tag_rejected',
  'conflict',
  'busy',
  'stale_diff',
  'stale_file',
  'partial_not_supported',
  'operation_in_progress',
  'no_operation',
  'empty_step',
  'not_in_history',
  'rebase_merge',
  'rebase_too_long',
  'rebase_stale',
  'pushed_commits',
  'not_conflicted',
  'markers_remaining',
  'local_changes',
  'nothing_to_stash',
  'stash_needs_staged',
  'stale_stash',
  'invalid_regex',
  'undo_blocked',
  'redo_blocked',
  'snapshot_conflict',
  'invalid_tag_name',
  'auth_failed',
  'no_identity',
  'key_exists',
  'invalid_key_name',
  'signing_passphrase',
  'signing_program',
  'signing_key_missing',
  'signing_failed',
  'signing_gpg',
  'host_unknown',
  'remote_not_found',
  'remote_unreachable',
  'destination_exists',
  'already_repository',
  'invalid_folder_name',
  'health_stale',
  'unsafe_url',
  'lfs_missing',
  'lfs_locks_failed',
  'lfs_unlock_uncommitted',
  'lfs_unlock_refused',
  'lfs_push_failed',
  'worktree_locked',
  'worktree_dirty',
  'worktree_exists',
  'invalid_worktree_name',
  'claude_not_found',
  'agent_not_found',
  'claude_desktop_not_found',
  'editor_not_found',
  'tool_not_found',
  'tool_failed',
  'claude_script',
  'nothing_to_merge',
  'merge_adds_nothing',
  'squash_conflict',
  'submodule_refused',
  'lfs_refused',
  'queue_not_ready',
  'queue_stale',
  'queue_adversary',
  'no_queue_feedback',
  'no_ci_failure',
  'split_mismatch',
  'rewind_head_moved',
  'green_published',
  'task_queue_full',
  'routine_blocked',
  'parent_not_merged',
  'commit_hook_failed',
  'patch_too_large',
  'patch_does_not_apply',
  'forge_unsupported',
  'forge_no_token',
  'forge_no_access',
  'forge_request_exists',
  'forge_rejected',
  'git_failed',
  'unsupported',
  'aborted',
  'cancelled',
  'internal',
  'in_use',
  'assistant_no_key',
  'assistant_key_shape',
  'assistant_key_rejected',
  'assistant_busy',
  'assistant_no_conversation',
  'assistant_empty',
  'assistant_restore_failed',
  'assistant_nothing_staged',
  'assistant_no_sources',
  'assistant_no_story_commits',
  'assistant_no_tour',
  'assistant_no_handover_summary',
  'assistant_problem',
  'assistant_local_problem',
  'assistant_local_endpoint',
  'assistant_cloud_problem',
  'assistant_cloud_setup',
  'assistant_no_conflicts',
  'assistant_confirm_required',
  'assistant_no_preview',
  'assistant_nothing_selected',
  'assistant_invalid_split',
  'assistant_invalid_spec',
  'assistant_invalid_brief',
  'assistant_invalid_tasks',
  'assistant_nothing_to_split',
  'assistant_split_too_large',
  'assistant_declined',
  'update_failed',
  'update_checksum',
  'update_signature',
  'update_busy',
  'update_no_installer',
  'voice_not_installed',
  'voice_download',
  'voice_checksum',
  'voice_busy',
  'voice_failed',
];

/** Wat een AppError naast de oorzaak nog kan meekrijgen. */
export interface AppErrorOptions extends ErrorOptions {
  /** Bij `auth_failed`: de remote die weigerde, een URL of bij SSH "gebruiker@host". Bij `remote_unreachable`: de host. */
  remote?: string;
}

/**
 * Een fout van de backend, met een code om op te reageren en het detail dat Go meegaf.
 */
export class AppError extends Error {

  /** Bij `auth_failed`: de remote die weigerde; anders leeg. */
  readonly remote: string;

  constructor(readonly code: ErrorCode, readonly detail: string, options?: AppErrorOptions) {

    super(detail === '' ? code : `${code}: ${detail}`, options);
    this.name = 'AppError';
    this.remote = options?.remote ?? '';
  }
}

/**
 * Zet een afgewezen aanroep om naar een AppError.
 *
 * Wails wijst af met een Error waarvan `cause` het JSON-object van de Go-fout is:
 * `{ code, detail }`. Een geannuleerde aanroep wijst af met een CancelError. Alles wat daar niet
 * op lijkt, wordt `unknown`.
 */
export function toAppError(error: unknown): AppError {

  if (error instanceof AppError) {
    return error;
  }

  if (error instanceof Error && error.name === 'CancelError') {
    return new AppError('cancelled', '', { cause: error });
  }

  const cause: unknown = error instanceof Error ? error.cause : undefined;

  if (isServiceError(cause)) {
    const code = KNOWN_CODES.includes(cause.code as ErrorCode) ? (cause.code as ErrorCode) : 'unknown';

    return new AppError(code, cause.detail ?? '', { cause: error, remote: cause.remote ?? '' });
  }

  const message = error instanceof Error ? error.message : String(error);

  return new AppError('unknown', message, { cause: error });
}

function isServiceError(value: unknown): value is { code: string; detail?: string; remote?: string } {

  return typeof value === 'object' && value !== null && typeof (value as { code?: unknown }).code === 'string';
}
