---
title: "SSH keys on a security key"
description: "Make or import an Ed25519-SK or ECDSA-SK SSH key whose private key stays on your FIDO2 security key, and sign with it after Hisar's approval and a touch."
---

# SSH keys on a security key

Keep an SSH key's private key on a FIDO2 security key, such as a YubiKey, and use it through Hisar's SSH agent like any other key.

A security key SSH key (`sk-ssh-ed25519` or `sk-ecdsa-sha2-nistp256`, the keys `ssh-keygen -t ed25519-sk` makes) never leaves the security key. Hisar keeps only what finds it again, in your vault, so a stolen vault or an unlocked Hisar signs nothing without the key in hand. Every signature needs Hisar's approval and then a touch on the key.

## Make one

In the Mac or Linux app, with one security key plugged in:

1. Choose **+ → SSH key**, then **Security key**.
2. Pick **Ed25519-SK**, or **ECDSA-SK** for keys without Ed25519, and give the key a title.
3. Choose the options you want:
   - **Require the key's PIN to sign** asks for the security key's PIN on every signature (OpenSSH's `verify-required`). The security key must have a PIN.
   - **Store the key on the security key** makes it a resident key, which `ssh-keygen -K` can load on another computer.
4. Choose **Create on security key**, enter the key's PIN if it asks, and touch it.

## Import one

If you already made a key with `ssh-keygen -t ed25519-sk`, import its file:

- **In the app:** **+ → SSH key → Import**, and paste the contents of `~/.ssh/id_ed25519_sk`, or use Import from the File menu.
- **From the command line:** `hisar import ~/.ssh/id_ed25519_sk`.

Hisar asks for the file's passphrase when it has one, stores the key without it, and takes the file's comment as the title. The security key itself is still needed to sign.

## Use it

Put the public key on the server or on GitHub as for any key (**Copy public key** on the key's page), and point `ssh` at Hisar ([Use Hisar as your SSH agent](./ssh-agent.mdx)). The key's page says **On your security key** and what signing takes.

When `ssh` or `git` asks for a signature:

1. Hisar's approval dialog asks first, as for any key, and says the key is on a security key.
2. Then Hisar asks for the key's PIN (for a key that requires it), to touch the key, or to plug it in if no connected key holds it. **Cancel** stops the signature.

A remembered approval skips the dialog, but never the touch.

[Sign Git commits](./sign-git-commits.md) works with a security key SSH key too, and so do [SSH certificates](./ssh-certificates.mdx): a certificate issued for the key is offered with it, and the security key signs. A security key SSH key can't be a certificate authority.

## Where it signs

Only on a Mac or Linux computer with the security key plugged in. The iPhone shows the key, its type (Ed25519-SK or ECDSA-SK) and its public key, but does not sign with it, and it makes and imports no SSH keys.

The design is in [Security key SSH keys](../security/ssh-agent.md#security-key-ssh-keys).
