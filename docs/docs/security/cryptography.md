---
title: "Cryptography and keys"
sidebar_label: "Cryptography and keys"
description: "The primitives, the key hierarchy from the master password and Secret Key down to each vault key, and how Go handles key memory."
---

# Cryptography and keys

The primitives, the key hierarchy from the master password and Secret Key down to each vault key, and how Go handles key memory.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

## Cryptographic primitives {#primitives}

All from the Go standard library or `golang.org/x/crypto`. No custom primitives.

| Purpose | Primitive | Go package |
|---|---|---|
| Password stretching | Argon2id | `golang.org/x/crypto/argon2` |
| Key derivation | HKDF-SHA256 | `crypto/hkdf` |
| Symmetric AEAD | XChaCha20-Poly1305 (24-byte random nonce) | `golang.org/x/crypto/chacha20poly1305` |
| Public-key wrapping | HPKE base mode, hybrid post-quantum KEM ML-KEM-768 + X25519, HKDF-SHA256, ChaCha20-Poly1305 (RFC 9180) | `crypto/hpke` |
| Signatures (key fingerprints, invites) | Ed25519 | `crypto/ed25519` |
| Authentication | OPAQUE (RFC 9807), ristretto255 suite | `github.com/bytemare/opaque` |
| Randomness | OS CSPRNG | `crypto/rand` |
| Share links only ([Share links](./sharing.md#share-links)), which a browser decrypts with WebCrypto | AES-256-GCM (12-byte random nonce), PBKDF2-HMAC-SHA256 for the optional passphrase | `crypto/aes`, `crypto/cipher`, `crypto/pbkdf2` |

Every ciphertext is versioned (`v1`) so primitives can be rotated later.

### Generated passwords and passphrases {#generated-passwords}

`core/item` generates both, and every app, the extension (through the desktop app) and `hisar generate` use it. A password
draws up to 256 characters (the apps offer 8 to 64) from the enabled classes, with at least one of each. A passphrase draws 3 to 20 words (default 5)
from the [EFF Large Wordlist for Passphrases](https://www.eff.org/dice) (7,776 words, embedded unchanged and pinned by its
SHA-256 in a test), joined by a hyphen, period, underscore, space, comma, or a random digit between each pair. Capitalize
upper-cases each word's first letter; Number adds a random digit to the end of one random word. Every word, digit and
position comes from `crypto/rand` by rejection sampling, so no word is likelier than another.

The entropy shown beside a passphrase is `words × log2(7776)` (about 12.9 bits a word, 64.6 for the default five), plus
`log2(10)` for each digit separator and `log2(10 × words)` for Number. Capitalize and the fixed separators add nothing,
because the attacker is assumed to know the settings.

The EFF wordlist is by the Electronic Frontier Foundation and is used under the
[Creative Commons Attribution 3.0 United States](https://creativecommons.org/licenses/by/3.0/us/) license (CC BY 3.0 US).

## Key hierarchy {#key-hierarchy}

```
master password ──Argon2id──► k_pw ─┐
                                    ├─HKDF──► AUK  (Account Unlock Key) ──decrypts──► keyset
Secret Key ───────HKDF────────► k_sk ┘   └──HKDF──► auth secret ──► OPAQUE login

keyset = { sym key K_user, KEM seed (ML-KEM-768+X25519), Ed25519 signing key }
   └─ KEM public key ◄── HPKE-wraps ── vault key K_vault (one per vault, per member)
                                              └─ XChaCha20-Poly1305 ── items, attachments keys
```

### Secret Key {#secret-key}

- 128 bits from `crypto/rand`, generated on the user's first device. Never sent to the server.
- Display format: `H1-AAAAAA-XXXXX-XXXXX-XXXXX-XXXXX-XXXXXX` — version, 6-char account ID, 26 Crockford base32 chars.
- Stored on each device in the OS keychain (macOS Keychain, Windows Credential Manager, libsecret, iOS Keychain, Android Keystore).
- Printed on the Emergency Kit together with the server URL and email. The A4 PDF is generated client-side (`core/emergencykit`, gopdf with embedded Go fonts) and has a blank line for the master password, which is never printed. The QR payload is plain text, `HISARKIT1 ` followed by unpadded base64url UTF-8 JSON with the string fields `server`, `email`, and `secretKey`. Both native parsers reject malformed UTF-8 and UTF-16 or UTF-32 JSON, including encodings without a byte-order mark. Valid non-ASCII field values are preserved. The server is an http or https address with a host name and no user name or fragment; the generator and both parsers accept an internationalized host name as typed. The payload contains no colon and is not a URI. Scan it only inside Hisar. Copying, searching, or sharing the text still exposes the encoded Secret Key. iPhone and Android accept both this format and old printed `hisar://sign-in` kits. Old apps need manual entry for new kits, and old printed kits retain their custom-scheme dispatch risk.
- Desktop saves the kit through a native save dialog: right after sign up (the Secret Key stays in memory until the user confirms or the app locks), and later from Settings after re-entering the master password. The CLI has `hisar emergency-kit [-o file]`. Files are written with mode 0600, and the CLI never overwrites an existing file.

### Deriving AUK and the auth secret {#deriving-auk}

```
pw      = NFKD(master password), UTF-8
salt    = random 16 bytes, per account, stored on server (public)
k_pw    = Argon2id(pw, salt, t=24, m=64 MiB, p=4, len=32)
k_sk    = HKDF-SHA256(ikm=SecretKey, salt=accountID, info="hisar/v1/secret-key", len=32)
ikm     = k_pw || k_sk
AUK     = HKDF-SHA256(ikm, salt=nil, info="hisar/v1/auk",  len=32)
authKey = HKDF-SHA256(ikm, salt=nil, info="hisar/v1/auth", len=32)
```

- Argon2id parameters are stored per account so they can be raised later. 64 MiB is chosen to fit inside the iOS AutoFill extension memory limit, so cost is tuned with `t`. t=24 takes ≈ 270 ms on an M2 Pro; re-check on phones in Phase 4.
- Clients enforce `MinArgon2Params` and `MaxArgon2Params` in `core/crypt`. The accepted ranges remain 2 to 64 passes, 32 MiB to 1 GiB, and 1 to 16 lanes for existing accounts and exports. Values outside those bounds produce a readable error before derivation. The upper bound can still exhaust a constrained device. Lowering it requires a migration or an approved per-device resource policy.
- `authKey` is the OPAQUE password input. OPAQUE's internal key-stretching function is set to identity because stretching already happened. A server that steals the OPAQUE record still needs the Secret Key to guess the password.
- AUK and `authKey` are independent HKDF outputs: the server learns nothing about AUK from the login.

### Keyset {#keyset}

Generated at signup on the first device:

- `K_user`: 32 random bytes, encrypts the user's private data that is not in a vault: share link labels ([Share links](./sharing.md#share-links)) and the account preferences record with the favorites ([Favorites (the account preferences record)](./items.md#favorites)).
- Hybrid KEM keypair (ML-KEM-768 + X25519, derived from a 32-byte seed): receives vault keys. The hybrid stays secure as long as either half holds, so recorded traffic and DB dumps remain safe against a future quantum computer.
- Ed25519 keypair: signs the KEM public key bound to the account ID, and invites, so others can verify it ([Public key authenticity](./accounts.md#public-key-authenticity)).

The keyset is stored as three 32-byte seeds (`K_user`, KEM seed, Ed25519 seed); the key pairs are derived from them.

The private half is serialised and encrypted:

```
encKeyset = XChaCha20-Poly1305(key=AUK, nonce=random24, aad="hisar/v1/keyset"||accountID, plaintext=keyset)
```

The server stores `encKeyset`, the KEM public key, the Ed25519 public key and the signature `Ed25519.Sign("hisar/v1/kem-key" || accountID || kemPub)`.

### Vault keys {#vault-keys}

- Each vault has a random 32-byte `K_vault`.
- For every member, the server stores `0x01 || HPKE.Seal(memberKEMPub, info="hisar/v1/vault-key" || vaultID || memberAccountID, K_vault)`.
- Owner removal deletes the member's grant and marks `needs_rotation` under the same vault lock. First-party callers (`session.RemoveVaultMember`, including the apps and both CLI backends) complete rotation before reporting success. A raw `DELETE /vaults/{id}/access/{accountID}` leaves a persistent pending rotation for an owner's app to finish. Voluntary leave remains a separate non-rotating operation ([Renaming, deleting and leaving vaults](./sharing.md#renaming-deleting-and-leaving-vaults)).
  - The owner begins a `rotate` transition with protocol 1 and an explicit current generation. The server captures the item sequence, access revision, metadata revision and sealed name. Grant changes and organization entitlement changes advance the access revision. Renames advance the metadata revision. Every source page and the final commit check that snapshot.
  - The client reads at most 100 source records per page, with JSON below 8 MiB, and uploads bounded batches. It generates one new key and re-encrypts each page without collecting the entire vault in memory. Grants are uploaded separately in batches of at most 100. Every member's signed KEM key and the client's `MemberVerifier` must be accepted before wrapping. Tombstones are sealed with empty content without opening their old ciphertext, so malformed tombstones cannot prevent revocation.
  - Commit checks current owner authority, both directions of exact item-set equality, every base revision, and the exact remaining grant set and roles. It publishes the name, complete ciphertext set, grants, generation and sequences in one transaction, and clears `needs_rotation`. Old-key history is replaced by one charged current revision per item, not appended as free history. A conflict publishes nothing and the client reloads and retries up to three times. The activation transaction is proportional to vault size.
  - Before commit, the old generation remains intact. During a removal's pending rotation, the server refuses new ciphertext, moves, renames and key delivery under the exposed generation. Ordinary rotations without pending revocation allow edits during staging and reject the resulting stale snapshot. A committed operation is a receipt for a lost commit response. Abort never undoes a commit.
  - Post-removal confirmation and conflict reconciliation read the server directly. A readable offline cache with an older `needsRotation=false` marker cannot prove that a new generation committed. An unreachable confirmation returns an explicit revocation-pending error.
  - A begin supersedes the same owner's earlier uncommitted operations on the vault and deletes their staged copies in the same transaction. An app killed or suspended mid-staging loses its operation ID, so its owner's next begin, not the idle lease, ends the abandoned copy. Only one replacement of a generation can commit, so the superseded operation could never have completed beside the new one. Commit and abort also delete their staged copies when they end the operation. A begin is refused while two other owners' operations on the vault are live or still hold staged copies; committed receipts and aborted operations never count. Temporary ciphertext admission is based on the captured source ciphertext plus 256 bytes per record and the maximum wrapped-key bytes for the current recipients. Identical uploads consume no additional capacity. A successful page or upload renews the one-hour idle lease. Commit retains its receipt for one hour. Cleanup runs in bounded batches on begin, abort and every 30 seconds, skips locked operations and deletes only expired operations and their staged copies.
  - Staging has no aggregate item-count or request-size ceiling for the whole vault. The bounded legacy `POST /vaults/{id}/rotate` still has its 32 MiB, 50,000-item and 1,000-grant limits, and requires checked `accessRevision` and `metadataRevision`. New clients do not fall back to it when staging is unavailable or fails.
  - Copies the removed member downloaded before the rotation stay readable to them; that is unavoidable.
- Organization vaults ([Organizations, teams and organization vaults](./organizations.md)) use the same per-member wrapping: a team is a roster on the server, never a key. The server decides who is entitled to an organization vault from its teams; an owner's app wraps `K_vault` for each entitled account that has no wrapped key yet, and when an account loses its entitlement the server deletes its wrapped key at once and marks the vault for rotation, which an owner's app then performs as above, keeping every remaining member and role.

These snapshot checks provide atomicity with an honest server. They do not prove malicious-server freshness or that opaque ciphertext was sealed with the claimed key by a deliberately malicious authorized writer.

## Go memory handling {#go-memory-handling}

Go's garbage collector can copy memory and strings are immutable, so secrets cannot be reliably wiped. Rules:

- Keys and secrets are `[]byte`, never `string`, inside `core/`.
- Long-lived keys (AUK, keyset, vault keys) live in `memguard` enclaves and are opened only for the duration of an operation.
- Plaintext item data is zeroed after use where possible, and the lock action drops all references.

`Keyset.Wipe` clears the user key, both keyset seeds, the Ed25519 private key, and the derived seed exposed by the
hybrid HPKE key's `Bytes` method. Lock also clears the app's vault keys, cached and pending-import passkey private keys
and PRF secrets, and onboarding unlock material. Decrypted item strings, copies already returned to callers or UIs,
and expanded ML-KEM and X25519 private state hidden inside Go's HPKE implementation cannot be cleared through these
APIs. Dropping references does not guarantee physical erasure of those copies.

Next: [Accounts, devices and sessions](./accounts.md).
