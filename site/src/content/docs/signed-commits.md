---
title: Sign your commits
description: Sign commits with an SSH key you already have, see which commits are signed in History, and set up verification.
---

## The problem

Anyone can write `Jane Doe <jane@example.com>` into a commit. Git does not check. A signature
fixes that: you sign the commit with a key only you hold, and anyone with the matching public key can
check that the commit is yours and has not been changed since.

That is what the green **Verified** shield on GitHub, GitLab or Codeberg means, and what the
shield next to a commit in **History** shows in this app.

## The idea

Git can sign with an SSH key, the same kind you use to push. The app does not do the signing itself:
it sets three options in the git config, and from then on git signs every commit it makes. That
includes commits from revert, cherry-pick, merge and rebase, not only the ones you type a message
for.

Two separate things are involved:

- **Signing** needs your private key. Turn it on once.
- **Verifying** needs a list of who may sign with which key. For SSH, git calls that list an
  **allowed signers** file: one line per person, with an email address and a public key. Without
  that file git cannot say a signature is good, only that one exists.

## How to use it

1. Click the gear (**Settings**) in the top bar and open the **Credentials** tab. Scroll to
   **Commit signing**, below **SSH keys**. No key yet? Make one under **SSH keys** first.
2. Under **Where**, choose **Only in** the current repository, or **All repositories (your global
   git config)**. With no repository open only the global choice is there.
3. Pick the key in **SSH key**. A key with a passphrase is marked with a hint (see below).
4. Leave **Also show my own commits as verified in History** ticked if you want verification (see
   below), then press **Turn on signing…**.
5. The app first shows what it will change: each config key with the old and the new value, and
   the line it will add to the allowed signers file. Nothing has changed yet. Press **Apply**, or
   **Cancel**.

![Commit signing in Settings, with the scope choice, a key picked, and the list of config changes shown before Apply](../../assets/screenshots/signing-settings.png)

The status line above the form tells you what is in force, for example "Commits in tidewatch are
signed with the SSH key id_ed25519, from …". **Turn off…** shows a plan the same way.

Hosts show your commits as verified only after you add the **public** key to your account there as a
signing key. The app says so below the form.

### What you see afterwards

In **History**, a commit with a signature has a small shield before its subject. Hover for the
words. The colour tells the state:

| Shield | Words | Meaning |
|---|---|---|
| Green | **Signed and verified** (with "by" and the email) | The key is in your allowed signers file. |
| Grey | **Signed, not verified** | A signature exists, but git cannot confirm it (see below). |
| Red | **Bad signature** | The commit changed after signing, or the signature is not from that key. |
| Amber | **Signature or key expired** | The signature or its key has expired. |
| Red | **Signed with a revoked key** | The key has been revoked. |

Unsigned commits have no shield. Select a commit and its details show the same line with the
format (SSH, GPG or X.509), the key fingerprint and, if it is one of yours in `~/.ssh`, "(your key
id_ed25519)", plus a sentence on why it is not verified, if it is not. Some of these sentences end
in a link **Set up verification…** that jumps to the settings.

### Why "not verified"

The grey shield has three causes, each in its own words:

- Git has no allowed signers file: "Git can only verify SSH signatures with an allowed signers file,
  a list of who may sign with which key."
- The key is not in your allowed signers file, or (GPG) GPG does not trust the key.
- Git could not check it: `ssh-keygen` or `gpg` is missing, or the public key is not known.

Your own commits are most often the first. Press **Set up verification…** (under the form, or in the
commit details). The app then writes an allowed signers file in its own folder, with one line:
your `user.email` and your public key, and points `gpg.ssh.allowedSignersFile` at it. It needs your
email address to be set. If you already use a different allowed signers file, the app leaves it alone
and tells you; add your key to that file yourself.

### A key with a passphrase

Git asks for the passphrase at every commit. The app shows the question in its own dialog. If you
cancel, or type it wrong, the commit fails with "Signing needs the passphrase of your SSH key: type
it when asked, or add the key to ssh-agent. Staged changes stay staged." If the key is loaded in
`ssh-agent` (`ssh-add`), git uses it from there and nothing is asked.

### If you sign with GPG already

The app leaves GPG alone. It shows "You sign commits with GPG. The app leaves that as it is, unless
you choose to replace it with SSH below." To switch, tick **Replace GPG signing with this SSH key**;
without it **Apply** stays disabled.

## Under the hood

**Apply** writes these keys, with `git config --global` or `--local` depending on **Where**
(`--local` is the `.git/config` of the repository):

```
gpg.format = ssh
user.signingkey = <path to the .pub file of the key>
commit.gpgsign = true
```

and, with verification, `gpg.ssh.allowedSignersFile = <the app's allowed_signers file>`. The key
is the `.pub` file: `ssh-keygen` then signs through `ssh-agent` if it has the key, and otherwise
with the private key next to it.

**Turn off…** removes `commit.gpgsign`; `gpg.format` and `user.signingkey` stay, so you can still
verify old commits. Turned off in one repository while the global config signs, it sets
`commit.gpgsign = false` there.

History reads the signature from the commit object and asks git to check it with
`git log --no-walk --format=%G?…`. It only does so for the commits in view, and remembers the
answer for ten minutes; changing settings in the app clears that.

## When it goes wrong

The messages come from git, translated into the app's words:

- **Passphrase wrong or cancelled.** See above. Your staged changes stay staged; commit again.
- **"Git could not run ssh-keygen (OpenSSH 8.2 or newer)".** Install OpenSSH, or turn signing off.
- **"The signing key (user.signingkey) no longer exists."** You deleted or moved the key. Choose
  another in Settings, or turn signing off. Settings also warns about this in red while the key is
  missing.
- **"There is no public key (.pub) next to the signing key."** Git can still sign; the app just
  cannot show which key it is.

## Related

- [Changes and commits](../changes-and-commits/)
- [History](../history/)
- [Logins and privacy](../logins-and-privacy/)
