import { Signal, computed } from '@angular/core';

import { AppError, ErrorCode, toAppError } from './app-error';

const MESSAGES: Record<ErrorCode, string> = {
  invalid_argument: 'The app passed an invalid value to the backend.',
  unknown_revision: 'There is no commit, branch or tag with this name. Use a hash, or the name of a branch or tag.',
  git_not_found: 'Git was not found. Install git and make sure it is on the PATH.',
  not_found: 'This folder does not exist (anymore).',
  folder_removed: 'This folder does not exist (anymore).',
  not_repository: 'This folder is not part of a git working tree.',
  not_open: 'This repository is not open (anymore).',
  nothing_to_commit: 'Nothing is staged to commit.',
  invalid_branch_name: 'That is not a valid branch name: no spaces, "..", "~", "^", ":", "?", "*", "[" or "\\", and it cannot end in ".lock" or "/".',
  not_merged: 'This branch has commits that are not on any other branch.',
  no_upstream: 'This branch has no upstream yet. Push it first.',
  no_remote: 'There is no remote to push to. Add one with "git remote add".',
  detached: 'HEAD is detached. Switch to a branch first.',
  needs_strategy: 'Choose whether to merge or rebase.',
  push_rejected: 'The remote has commits you do not have yet. Pull first, or force push if you rewrote them.',
  stale_push: 'It changed here or on the remote since you looked. Nothing was pushed; look again.',
  tag_on_remote: 'The remote already has a different tag with this name. Nothing was pushed; delete it there first if it should be replaced.',
  tag_rejected: 'The remote refused to change this tag. It may be protected.',
  push_elsewhere: 'A normal push of this branch goes somewhere else than its upstream, so the app does not force push it.',
  conflict: 'There are conflicts. Resolve them in Changes, then continue from the bar at the top.',
  busy: 'A sync, merge or rebase is already running for this repository.',
  stale_file: 'The file changed on disk after you opened it, so it was not saved.',
  stale_diff: 'The file has changed in the meantime. The diff has been refreshed; select the lines again.',
  partial_not_supported: 'This file can only be handled as a whole (binary, renamed or conflicted).',
  operation_in_progress: 'A merge, rebase, cherry-pick, revert or bisect is already in progress. Finish or abort it first.',
  no_operation: 'No merge, rebase or bisect is in progress (anymore).',
  empty_step: 'After resolving, this commit no longer adds anything. Skip it.',
  not_in_history: 'This commit is not part of the current branch, so an interactive rebase from here is not possible.',
  rebase_merge:
    'There is a merge commit between this commit and HEAD. An interactive rebase only works on a straight line of commits; the app does not rebuild merges. Start from a commit after the merge.',
  rebase_too_long: 'That is more than 500 commits to rewrite. Start from a more recent commit.',
  rebase_stale: 'The branch has changed since you opened the editor. Open it again.',
  pushed_commits: 'This rewrites commits that are already pushed. Confirm that you will force-push the branch afterwards.',
  not_conflicted: 'This file no longer has a conflict.',
  markers_remaining: 'The file still contains conflict markers.',
  local_changes: 'Your local changes are in the way: git would overwrite them.',
  nothing_to_stash: 'There are no local changes to stash.',
  stash_needs_staged: 'These lines build on staged changes, so they cannot be stashed on their own. Unstage first, or stash the whole file.',
  stale_stash: 'The list of stashes has changed in the meantime. Choose the stash again.',
  invalid_regex: 'That is not a valid regular expression. Fix it, or search for the text as it is.',
  undo_blocked: 'This can no longer be undone.',
  redo_blocked: 'This cannot be redone.',
  snapshot_conflict: 'These files have changed since the snapshot. Restoring would overwrite that work, so nothing was restored. Commit, stash or discard those changes first.',
  invalid_tag_name: 'That is not a valid tag name: no spaces, "..", "~", "^", ":", "?", "*", "[" or "\\".',
  auth_failed: 'The remote did not accept your login.',
  no_identity: 'Git does not know your name and email address yet; every commit needs them.',
  key_exists: 'A key with this name already exists. Choose another name; the app never overwrites a key.',
  invalid_key_name: 'A key name can only contain letters, digits, ".", "_" and "-", cannot end in ".pub" or ".", and cannot be a Windows device name such as NUL or CON.',
  signing_passphrase: 'Signing needs the passphrase of your SSH key: type it when asked, or add the key to ssh-agent. Staged changes stay staged.',
  signing_program: 'Git could not run ssh-keygen (OpenSSH 8.2 or newer) to sign the commit. Install it, or turn signing off in Settings.',
  signing_key_missing: 'The signing key (user.signingkey) no longer exists. Choose another key in Settings, or turn signing off.',
  signing_failed: 'Git could not sign the commit. Check commit signing in Settings, or turn it off.',
  signing_gpg: 'Commits are signed with GPG here. Choose to replace it with SSH first.',
  host_unknown: 'The host in this address could not be found. Check the address for typos, and check your network connection.',
  remote_not_found: 'There is no repository at this address, or you have no access to it. Check the address, and that you are signed in with the right account.',
  remote_unreachable: 'The server of the remote did not answer. It may be switched off, or your network is down; try again later.',
  destination_exists: 'A folder with this name already exists there and is not empty. Choose another name or location.',
  already_repository: 'This folder already is a git repository. Open it instead.',
  invalid_folder_name: 'That is not a valid folder name: no "/", "\\", ":", "*", "?", quotes, "<", ">" or "|", and it cannot start or end with a space or end with a ".".',
  generator_failed: 'The generator of the project stopped with an error. Its output says why; the app removed the folder it made.',
  health_stale: '.gitattributes changed in the meantime. The check ran again; look at the proposal again.',
  unsafe_url:
    'A submodule has an address the app does not fetch from, such as ext::, which can run any command. ' +
    'Check .gitmodules and .git/config; if you trust the address, fetch it in a terminal.',
  lfs_missing: 'Git LFS is not installed. Install git-lfs and check again.',
  lfs_locks_failed: 'Git LFS could not read or change the locks. The remote may have no LFS server, or no lock support, or you are not signed in.',
  lfs_unlock_refused: 'The LFS server did not unlock this file. The lock may belong to someone else.',
  lfs_push_failed: 'Git LFS could not send the files to the LFS server. Check the connection and your login, and try again.',
  lfs_unlock_uncommitted: 'This file has changes that are not committed yet. Commit or discard them first, or unlock it anyway.',
  worktree_locked: 'An agent is still running in this worktree. Let it finish, or use Force remove… in its menu to stop it and remove the worktree.',
  worktree_dirty: 'The worktree has changes that are not committed yet.',
  worktree_exists: 'A worktree or branch with this name already exists. Choose another name.',
  invalid_worktree_name: 'A name can only contain letters, digits, "-" and "_", starts with a letter or digit, and is at most 64 characters.',
  claude_not_found: 'Claude Code was not found. Install it and make sure "claude" is on the PATH.',
  agent_not_found: 'The agent was not found. Install it and make sure its program is on the PATH.',
  claude_desktop_not_found: 'Claude Desktop was not found. Install it, and open it once so that Windows knows it opens claude:// links.',
  editor_not_found: 'The editor was not found. Check the command under Settings, or clear it to use the program Windows knows for this file type.',
  tool_not_found: 'The diff or merge tool was not found. Check its command under Settings.',
  tool_failed: 'The merge tool ended with an error, so nothing was changed.',
  claude_script:
    'Claude Code is installed as a script (claude.cmd) that the app cannot pass a task to safely. Install Claude Code with the native installer, or start it without a task.',
  nothing_to_merge: 'This branch has no commits that are not in the base branch yet: there is nothing to merge.',
  merge_adds_nothing: 'No merge commit was made: the content of this branch is already in the base branch. You can remove the branch.',
  squash_conflict:
    'The squash merge would conflict, so nothing was changed. Merge the other way first (or rebase the branch) to resolve the conflicts, then squash.',
  submodule_refused: 'The submodule was not changed.',
  lfs_refused: 'What Git LFS tracks was not changed.',
  queue_not_ready: 'This branch is not ready to merge yet: wait until its trial merge is tested, or try again.',
  queue_stale: 'The base branch or this branch moved since the test. The merge queue tests it again; merge it once it is ready.',
  queue_adversary:
    'An adversary found a test that fails on this branch. Look at it under Try to break it in the merge dossier; merging from the dossier is your choice.',
  forge_unsupported: 'The forge behind this remote cannot make pull requests, merge requests or issues from the app (yet). GitHub, GitLab, Forgejo and Gitea can.',
  forge_no_token:
    'The app has no login for this forge, so it cannot make this. Add a token for the forge under Settings → Forge tokens; with an https remote, the login git has stored works too.',
  forge_no_access: 'The forge refused the login or does not allow this. Sign in again, or check that the login may create requests or issues.',
  forge_request_exists: 'There is already an open request for this branch and base.',
  forge_rejected: 'The forge refused the request.',
  no_ci_failure: 'The forge reports no failed CI job for this commit. Has the branch been pushed, and has the CI finished?',
  patch_does_not_apply: 'Git cannot apply this patch to the files as they are now.',
  patch_too_large: 'The patch is larger than 32 MB. Share it another way, for example by pushing a branch.',
  commit_hook_failed: 'A hook stopped the commit. Fix what it reports and commit again, or commit anyway, which skips the hooks.',
  parent_not_merged: 'This agent builds on another agent that is not merged yet. Merge that one first: this branch contains its commits.',
  task_queue_full: 'The task queue is full (50 tasks). Start or remove one first.',
  routine_blocked: 'This routine cannot start right now.',
  rewind_head_moved: 'The branch has moved since then (a commit, reset or checkout). Rewinding only brings back files, not commits: reset the branch first, or pick a newer point.',
  green_published: 'A commit made after that round is already on a remote. Going back would rewrite pushed work, so nothing was changed.',
  split_mismatch: 'The new commits did not add up to the old ones, so nothing was changed.',
  no_queue_feedback: 'The merge queue has nothing (left) for the agent to fix in this branch: it may be testing it again.',
  git_failed: 'Git returned an error.',
  unsupported: 'The app cannot do this (yet).',
  aborted: 'The action was aborted; nothing has changed.',
  cancelled: 'The action was canceled.',
  internal: 'Something went wrong internally.',
  in_use:
    'Another program has a file or folder here open, such as a terminal, an editor or a Claude session that works in it. ' +
    'Close it and try again.',
  assistant_no_key: 'Connect an Anthropic API key in Settings first.',
  assistant_key_shape: 'This does not look like an Anthropic API key: those start with "sk-ant-".',
  assistant_key_rejected: 'Anthropic did not accept the key.',
  assistant_busy: 'The AI is still working on the previous answer.',
  assistant_no_conversation: 'This conversation no longer exists. Start a new conversation.',
  assistant_empty: 'Type a question first.',
  assistant_restore_failed: 'Restoring to the restore point failed.',
  assistant_nothing_staged: 'Nothing is staged to write a message for.',
  assistant_no_sources: 'The AI found no commit to base an answer on, so there is no answer. Try asking in other words.',
  assistant_no_story_commits: 'There are no commits to tell a story about, or all of them were left out.',
  assistant_no_tour: 'There are no folders to summarize, or the AI named none of the folders on the map, so nothing is shown. Try again.',
  assistant_no_handover_summary: 'There is nothing to summarize, or the AI gave no usable summary. Try again, or keep the note as it is.',
  assistant_problem: 'The AI could not give an answer.',
  assistant_local_problem: 'The local model could not give an answer.',
  assistant_local_endpoint: 'The local model endpoint cannot be used.',
  assistant_cloud_problem: 'The AI provider could not give an answer.',
  assistant_cloud_setup: 'The AI provider needs a key and a model first. Set them under Settings, AI assistance.',
  assistant_no_conflicts: 'There are no conflicts left in the result.',
  assistant_confirm_required:
    'This repository is set to show what is sent to an AI provider first, and this function cannot show that beforehand. ' +
    'Clear "Always show this before sending anything" in the Show what is sent window to use it.',
  assistant_no_preview: 'That preview is no longer available. Ask again.',
  assistant_nothing_selected: 'Everything was left out, so there is nothing to send.',
  assistant_invalid_split: 'The AI did not put every change in exactly one commit, so the proposal is not used. Try again.',
  assistant_invalid_spec: 'The AI did not write a spec with 1 to 8 acceptance criteria, so it is not used. Try again.',
  assistant_invalid_brief: 'The AI did not write a usable task, so your text is kept. Try again.',
  assistant_invalid_tasks:'The AI did not give a usable list of tasks, so it is not used. Try again.',
  assistant_nothing_to_split: 'There is only one change here, so there is nothing to divide.',
  assistant_split_too_large: 'There are too many changes for a proposal. Split from a newer commit, or divide them by hand.',
  assistant_declined: 'You chose not to send it, so nothing was sent.',
  update_failed: 'Codeberg could not be reached, or returned something unexpected.',
  update_checksum: 'The downloaded installer does not match the checksum of the release. It has been discarded; nothing was installed.',
  update_signature: 'The checksums of this release are not signed with the key of this app. Nothing was installed.',
  update_busy: 'An update is already being installed.',
  update_no_installer: 'This release has no installer for this computer.',
  voice_not_installed: 'Speech recognition is not installed yet. Click the microphone to download it.',
  voice_download: 'The speech recognition could not be downloaded. Check your network connection and try again.',
  voice_checksum: 'A downloaded speech recognition file does not match its checksum. It has been discarded; nothing was installed.',
  voice_busy: 'Speech recognition is already being downloaded.',
  voice_failed: 'The speech recognition failed on this recording. Try again.',
  unknown: 'Something went wrong in the connection with the backend.',
};

/**
 * De melding bij een fout die een signal bewaart, voor in een template: `null` zolang er geen fout is.
 * Met `withDetail` staat wat het backend erbij zegt tussen haakjes achter de melding.
 */
export function errorText(error: Signal<AppError | null>, withDetail = false): Signal<string | null> {

  return computed(() => {
    const current = error();

    if (current === null) {
      return null;
    }

    return withDetail ? describeErrorDetailed(current) : describeError(current);
  });
}

/**
 * Een melding voor de gebruiker bij een fout van de backend.
 */
export function describeError(error: AppError): string {

  if (error.code === 'assistant_cloud_problem' && error.detail) {
    return describeCloudProblem(error.detail);
  }

  if (error.code === 'agent_not_found' && error.detail) {
    return `${error.detail} was not found. Install it and make sure it is on the PATH.`;
  }

  if (error.code === 'assistant_cloud_setup' && error.detail) {
    return `${MESSAGES.assistant_cloud_setup} (${error.detail})`;
  }

  if (error.code === 'auth_failed') {
    return describeAuthFailure(error.remote, error.detail);
  }

  if (error.code === 'remote_unreachable' && error.remote !== '') {
    return `${error.remote} did not answer. The server may be switched off, or your network is down; try again later.`;
  }

  return MESSAGES[error.code];
}

/**
 * Wat de gebruiker te lezen krijgt bij een fout van een aanbieder in de cloud; `detail` is "naam: soort: melding". Er is
 * nooit een terugval op Claude, en dat staat erbij.
 */
export function describeCloudProblem(detail: string): string {

  const [name = 'The AI provider', kind = '', ...rest] = detail.split(': ');
  const message = rest.join(': ').trim();

  switch (kind) {
    case 'key':
      return `${name} did not accept the key (anymore). Save a new one under Settings, AI assistance, Providers; nothing was sent to Claude instead.`;
    case 'billing':
      return `${name} accepted the key, but the account has no API plan or budget. Activate one in the ${name} console; nothing was sent to Claude instead.`;
    case 'unreachable':
      return `${name} could not be reached. Check the internet connection; nothing was sent to Claude instead.`;
    case 'timeout':
      return `${name} did not answer in time. Nothing was sent to Claude instead.`;
    case 'invalid':
      return `${name} gave an answer the app cannot read${message === '' ? '' : ` (${message})`}.`;
    default:
      return `${name} returned an error${message === '' ? '' : ` (${message})`}. Nothing was sent to Claude instead.`;
  }
}

/**
 * De melding bij een handeling op de forge (mergen, reageren, goedkeuren). Bij een weigering is de uitleg van de app zelf
 * al de melding: die zegt de reden van de forge of welk recht van het token mist, en "The forge refused the request"
 * ervoor zou alleen herhalen.
 */
export function describeForgeAction(error: AppError): string {

  if (error.code === 'forge_rejected' && error.detail) {
    return error.detail;
  }

  return describeError(error);
}

/** De melding bij een fout van onbekend type: eerst naar een AppError gemaakt, zoals `toAppError` doet. */
export function describeCaught(error: unknown): string {

  return describeError(toAppError(error));
}

/** Geweigerde invoer zegt zelf wat er mis is ("Not saved: the pattern is malformed."); een andere fout met zijn toelichting. */
export function describeRefusal(error: AppError, prefix: string): string {

  return error.code === 'invalid_argument' && error.detail ? `${prefix}: ${error.detail}.` : describeErrorDetailed(error);
}

/** De melding, met wat het backend erbij zegt tussen haakjes. */
export function describeErrorDetailed(error: AppError): string {

  return error.detail ? `${describeError(error)} (${error.detail})` : describeError(error);
}

/**
 * De melding bij een remote die de login of SSH-sleutel weigerde, met de host erin als git hem noemde. "could not read Username"
 * betekent dat er geen login was om te weigeren: git vond er geen en de aanmelding (het venster van de Git Credential Manager)
 * werd niet afgerond. Dat is iets anders dan een login die niet klopt, en wie "did not accept your login" leest, gaat zijn
 * wachtwoord of token controleren terwijl het inloggen alleen opnieuw moet.
 */
function describeAuthFailure(remote: string, detail = ''): string {

  if (remote === '') {
    return MESSAGES.auth_failed;
  }

  if (/^https?:\/\//i.test(remote) && /could not read (?:Username|Password) for/.test(detail)) {
    return `There is no saved login for ${remoteHost(remote)}, or signing in was not finished. Try again and sign in when git asks.`;
  }

  if (/^https?:\/\//i.test(remote)) {
    return `${remoteHost(remote)} did not accept your login. Sign in again, perhaps with another account or a new token.`;
  }

  return `${remoteHost(remote)} did not accept your SSH key. Check that the public key is added to your account there.`;
}

/**
 * De host van een remote: uit een URL, of uit "gebruiker@host" bij SSH.
 */
export function remoteHost(remote: string): string {

  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(remote)) {
    try {
      return new URL(remote).host;
    } catch {
      return remote;
    }
  }

  return remote.slice(remote.lastIndexOf('@') + 1).split(':')[0];
}
