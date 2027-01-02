---
title: "Sign Git commits"
description: "Sign Git commits and tags with an SSH key in Hisar, through hisar-ssh-sign."
---

# Sign Git commits

Sign your Git commits and tags with an SSH key kept in Hisar, so GitHub and GitLab show them as verified.

Git can sign with SSH keys. Hisar ships `hisar-ssh-sign`, which Git runs in place of `ssh-keygen` to sign: it asks Hisar's SSH agent, whatever `SSH_AUTH_SOCK` says, so you need no wrapper script. Hisar never changes your Git configuration itself.

## Set it up

1. Add the key to Hisar and set up the [SSH agent](./ssh-agent.mdx).
2. Open the key and choose **Set up commit signing**. Hisar shows the commands with the right path and public key. Copy them into a terminal. On a Mac they look like this:

   ```sh
   git config --global gpg.format ssh
   git config --global gpg.ssh.program /Applications/Hisar.app/Contents/Helpers/hisar-ssh-sign
   git config --global user.signingkey "key::ssh-ed25519 AAAA…"
   git config --global commit.gpgsign true
   ```

   On Linux the program is `/usr/bin/hisar-ssh-sign` from a `.deb` or `.rpm`, or `~/.local/share/hisar/bin/hisar-ssh-sign` from an AppImage or Flatpak. The standalone `hisar` archives for macOS and Linux also contain it.
3. Add the same public key to GitHub as a **Signing key** (**Settings → SSH and GPG keys → New SSH key**, key type **Signing Key**), or to GitLab with the usage **Signing**.
4. Make a commit. Hisar's approval window shows the commit's subject and branch; approve it.

For tags, also set `git config --global tag.gpgsign true`.

## Approvals

Each signature asks, even when you approved the same key for SSH a moment ago. A rebase that rewrites twenty commits asks twenty times, unless you turn on remembering: **Settings → SSH & Git → Set up commit signing and remember approvals**. Your iPhone can answer these requests too.

## Verify signatures

`hisar-ssh-sign` hands every other command to `ssh-keygen`, so `git log --show-signature` works once Git knows which keys to trust:

```sh
echo "you@example.com $(cat key.pub)" >> ~/.config/git/allowed_signers
git config --global gpg.ssh.allowedSignersFile ~/.config/git/allowed_signers
git log --show-signature -1
```

## If signing fails

"Hisar isn't running. Open the Hisar app and try again." `hisar-ssh-sign` doesn't start the app. Open Hisar, or turn on **Settings → General → Open Hisar at login**.

Next: [SSH certificates](./ssh-certificates.mdx).
