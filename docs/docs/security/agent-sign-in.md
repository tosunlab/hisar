---
title: "Agent sign-in to websites"
sidebar_label: "Agent sign-in"
description: "How Hisar signs an agent in to a website without handing it the password: the checks, the transaction and its limits."
---

# Agent sign-in to websites

How Hisar signs an agent in to a website without handing it the password: the checks, the transaction and its limits.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

A computer-use agent, such as Hermes' `computer_use` or an MCP client with cua-driver's native window tools, drives the user's browser through screenshots, clicks and typing. Typing a password would put it in tool arguments, transcripts and logs. Instead, the agent calls `sign_in` on `hisar mcp` with the window it controls. Hisar for Mac or Linux observes the destination, asks unless a grant covers it, fills and submits the login, then attempts to clear remaining entries and reports the cleanup evidence.

The agent receives the outcome and login metadata, never the password or one-time code. It cannot supply an unverified destination URL. Hisar reads the destination from the browser and binds the approved operation to that origin. Use native window controls for this workflow, not a CDP browser tool. Hisar refuses debuggable browsers.

`core/signin` holds the policy and the transaction (`Signer.Inspect`, `Signer.Run`) behind a `Driver`; `desktop/axfill` is the driver: on the Mac Objective-C over the Accessibility API, on Linux AT-SPI over D-Bus with X11 and XTest (below). `core/app/agentsignin.go` finds the logins and reads the approved one; `core/clisocket/agentsignin.go` asks and keeps grants. Elsewhere `axfill.New` returns nil and `sign_in` fails with "Signing in to websites works only in Hisar for Mac and Linux."

**Flow.**

```mermaid
sequenceDiagram
    participant Agent as Agent (model and harness)
    participant Cua as cua-driver
    participant MCP as hisar mcp
    participant App as Hisar for Mac
    participant Browser
    participant User
    Agent->>Cua: list_windows
    Cua-->>Agent: pid, window_id
    Agent->>MCP: sign_in(pid, window_id, login?)
    MCP->>App: agent.signin on cli.sock
    App->>Browser: read the window through Accessibility
    Browser-->>App: process, frames, fields, buttons
    App->>App: browser by code signature, not debuggable, sign-in form, origin, matching logins
    App->>User: dialog with website, browser, login and duration
    User-->>App: Touch ID, master password or phone
    App->>Browser: read again, same process, browser and origin
    App->>App: read the login, same revision and vault visibility
    loop each step while the page stays on the approved origin
        App->>Browser: enter, count characters, press submit
        App->>Browser: watch the page, dismiss the save-password prompt
    end
    App->>Browser: clear what may remain, watch for the prompt
    App-->>MCP: outcome, cleanup, website, browser, login metadata, steps
    MCP-->>Agent: result without a secret
```

**Setting.** Settings → Developer tools → Coding agents → Website sign-in, "Let agents sign in to websites in your browser", is off by default and kept per device (`agentSignIn` in `desktop.json`, kept on sign-out). On the Mac, turning it on asks macOS for the Accessibility permission for Hisar (`AXIsProcessTrustedWithOptions` with the prompt). Linux has no such permission; the row says whether the session has an X11 display with XTest and X-Resource and an accessibility bus, and shows the command that starts a browser with accessibility on. A call while it is off or that access is missing fails with a sentence that says which.

**The destination, as Hisar observes it.** `Inspect` reads the window `window_id` names and refuses unless all of these hold:

- The window server lists that window as an ordinary window (layer 0) of `pid`, on screen: a window on another Space or minimized is refused, since its page cannot be read. The driver maps the window ID to the accessibility window itself, never by its frame.
- The process matches a browser in `core/signin/browsers.go` by the system-verified signature of the running process ([Agent harnesses](./coding-agents.md#harnesses)). The rows are Brave Browser (`com.brave.Browser`, `KL8N8XSYF4`), Google Chrome (`com.google.Chrome`, `EQHXZ8M8AV`) and Microsoft Edge (`com.microsoft.edgemac`, `UBF8T346G9`). Adding a browser requires a successful sign-in through `desktop/axfill`'s `TestIntegrationSignIn`. Tested with Brave, Chrome 156 and Edge 156 on macOS 26. Safari and Arc are not supported. The driver has only Chromium's accessibility-value entry and clear path, with a separate Return-submit action.
- The browser accepts no remote debugging: its arguments have neither `--remote-debugging-port` nor `--remote-debugging-pipe`, and its profile folder (`--user-data-dir`, else the row's default under `~/Library/Application Support`) has no `DevToolsActivePort` file whose port accepts a TCP connection on 127.0.0.1 within 300 ms. Arguments that cannot be read, or a relative `--user-data-dir` without the process's working directory, count as debuggable. `--load-extension` does not count.
- The top document is a website, and the page shows a sign-in form (below). The form's frame has an http or https URL, whose origin is the scheme, the lower-case host (internationalized names in punycode) and the port without the scheme's default. It must be https, or http on `localhost` or a loopback address, and every frame above the form's must have the same origin, so a sign-in form another site frames is refused.

Chromium builds its web accessibility tree for assistive apps that ask. When the tree is not ready, the driver sets `AXManualAccessibility` and `AXEnhancedUserInterface` on the browser process. It returns each field's derived `isSecure` flag, role description as `inputType`, label, DOM identifier, placeholder, editable state, visibility flag and character count, never its text. Visibility requires an at-least-8-by-8-point frame whose midpoint lies in the top web area. It does not require the entire field frame to lie inside it.

**On Linux.** Hisar for Linux signs in on X11, and to browsers running under XWayland in a Wayland session; a native Wayland window has no X11 window ID, and Wayland lets no program type into another's window. Tested with Debian's Chromium 156 on Xvfb with openbox, in CI (`scripts/test-agent-sign-in-linux.sh`). Supported browsers are Google Chrome, Chromium, Brave and Microsoft Edge, recognized by their package's executable (`/opt/google/chrome/chrome`, `/usr/lib/chromium/chromium` and Fedora's and Ubuntu's `chromium-browser` paths, `/opt/brave.com/brave/brave`, `/opt/microsoft/msedge/msedge`), owned by root and writable only by root, in folders owned by root and writable only by root: Linux has no code signatures, and the user's own programs could not have placed or changed such a file. A browser from a Flatpak or Snap is not one of these and is refused. Profile folders are the rows' defaults under `~/.config`.

Chromium registers with AT-SPI only when started with `ACCESSIBILITY_ENABLED=1`, and puts its pages in the tree only with `--force-renderer-accessibility`; a browser without the switch, or not on the accessibility bus, is refused with the command that starts it with both (`ReasonInaccessible`). Chromium rewrites its command line on Linux into one string, so Hisar splits it again; a `--user-data-dir` that then names no folder, as one with a space would, counts as debuggable.

The agent names the browser's process ID and its X11 window ID (for example from `xdotool getactivewindow`). The window must be `_NET_ACTIVE_WINDOW`, viewable and not `_NET_WM_STATE_HIDDEN`, and created by `pid` as the X server reports it through the X-Resource extension (`XResQueryClientIds`), not `_NET_WM_PID`, which any client can set; a server without X-Resource gets no sign-in. AT-SPI does not name X windows, so the driver takes the application whose bus connection the bus daemon reports for `pid` (`GetConnectionUnixProcessID`) and its `BrowserRootView` frame with the X window's title and screen extents. Chromium does not mark its window active under every window manager, so the active state only decides between several such frames; another frame Chromium marks active, or no single match, makes the page unreadable. Two windows of one browser with the same title, at the same place and size, in the moment the title changes, remain indistinguishable; the keys still reach only the X window, below. The page is the one showing `document web` of that frame that no other document holds; two, as with a docked DevTools, make the page unreadable. Inputs and buttons come from `Collection.GetMatches`: an `entry` or `password text` with a `tag`, its name as the label, `id`, `placeholder` and `text-input-type` as the identifier, placeholder and input type, and the Text interface's character count; visibility is the Mac's, with `SHOWING` and `VISIBLE` states besides.

Chromium's web fields have no EditableText interface, so the driver types: it focuses the field (`GrabFocus`), then presses each key through XTest with the current keyboard map, Shift for a key's second level and, under Caps Lock, the opposite Shift for a key whose two levels are a letter's two cases (not for ß, whose key's other level is ?). A character the layout has no key for (without AltGr or a dead key) refuses the whole value before any key is pressed. Before every key it checks that the process instance is the same, the window is still the active one, the field still has the focus, the field is still in that window under the same frames, found again by walking up from the field, each at its origin, a password field is still one, no Shift, Control, Alt, Super or AltGr key is held and Caps Lock is as it was; it stops at the first difference and the transaction clears what it entered. XTest sends a key to the window with the X input focus, so the driver grabs the X server, checks that the focus is the target window or a window inside it created by `pid`, sends the key and ungrabs: no other client can move the focus in between. Every modifier it pressed is released whatever fails. Entering replaces the field's contents (Control+A, BackSpace), then waits until the character count is the value's. Clearing does the same and waits for zero. Buttons are pressed through their Action interface (`press`, or `activate` for an input). **Typed keys are X11 events: while Hisar types, any X11 client on the display can read them**, as it can read what the user types; on the Mac, Hisar sets the value through Accessibility instead.

The save-password bubble is a window of its own with the `BubbleFrameView` and `ImageButton` close control the Mac driver identifies. Chromium ignores a bubble's buttons for its double-click interval after it appears and after each press, so the driver presses no sooner than 600 ms after either, then reads the bubble again and presses the close control it finds in that reading, since Chromium may rebuild the bubble's accessibles meanwhile.

**The form.** `findForm` takes the first frame in document order with a sign-in step, using only visible, editable fields. `AXSecureTextField` (on Linux the `password text` role) identifies the password. The last text field before it that is not a code field is the username.

A frame with two secure fields is treated as a sign-up or change-password form and refused. A nonsecure field that calls itself a password is also refused. The classifier checks its label, identifier and placeholder for words including "password", "passwort", "contraseña", "mot de passe", "wachtwoord" and "senha".

A code field is nonsecure and names a code, with words including "code", "otp", "one-time", "2fa", "mfa", "totp", "verification", "authenticator", "digit" or "token". An exclusion list rejects words such as "postal", "zip", "promo", "coupon" and "invite". A run of 4 to 8 adjacent code fields is one field per digit.

A username-only step needs a sign-in button. The submit control is the first visible button whose title is or starts with a sign-in word, such as "sign in", "log in", "next", "continue", "submit" or "verify". Titles that name another route, such as "with", "passkey", "sso", "sign up", "create" or "forgot", are excluded. Without a submit control, Return in the last filled field submits.

Geometry cannot distinguish a transparent field from one the user sees. "Visible" means only the geometric checks above. The `invisible` page fixture records this limit.

**Matching logins.** Candidates are `OffersLoginFill` items in agent-visible vaults whose websites match the observed origin through `browserprotocol.IsURLMatch`. **Only fill on the exact host** requires the same host. With it off, hosts under the same registrable domain match. Ports must match, and a saved `http` website also matches an `https` page.

Candidates are sorted by title, then username. The optional `login` argument selects one item and fails if it is not saved for the origin. If no login matches, the request fails with a message that tells the agent not to ask for the password.

**Approval.** The dialog ([Coding agents: hisar mcp](./coding-agents.md#mcp)) says "{agent} wants to sign in to {origin}". It shows the origin, browser, login's vault, title and username. With several candidates the user picks one on the Mac. That dialog never goes to the phone.

Every agent dialog requires Touch ID, the master password, a security key touch where Settings chooses it ([Approving with a security key](./accounts.md#approving-with-a-security-key); the key signs the same sentence, so a changed login or duration asks the key again) or a verified phone answer (`RequiresPresence`). A click alone cannot approve it. Without Touch ID the dialog takes the master password. The Touch ID reason names the origin, username and duration, such as `allow "Hermes in Terminal" to sign in to https://tosunlab.com as user@example.com for 1 day`. Changing the login or duration cancels that check and starts a new one.

Agent checks use the native-context serialization of [Unlock (known device)](./accounts.md#unlock). Changing a choice during a locked approval restarts protected-key preparation as well as the prompt.

The phone can approve only one login, only for this time, and only while Hisar is unlocked. The dialog's deadline is normally 60 seconds, or two minutes when the request was also sent to a phone. `hisar mcp` waits up to five minutes for the app.

While Hisar is locked, `PrepareAgentSignIn` returns the destination without logins. A covering retained Always grant can supply the login without a dialog as described below. Otherwise, the dialog unlocks Hisar ("Hisar shows the login saved for this website after you unlock it"). Hisar then observes the window again: a destination that differs in window, process instance, browser or origin is refused ("The window changed while the user was approving …"), and with several logins the user is asked once more to pick one.

**Grants.** A dialog that names secrets, for `run_with_secrets`, `get_one_time_code`, `get_secret` and `sign_in`, has a duration menu: **Only this time** (the default), **For 1 hour**, **For 1 day** and **Always**. A longer choice is a grant that covers exactly what the dialog named: for a run, each secret (vault, item, field); for a reveal, that one field; for a code, that item's code; for a sign-in, that item at exactly that origin (`signin/{vault}/{item}/{origin}`). Use, reveal and sign-in grants never cover one another. Who holds a grant:

- *A recognized harness* ([Agent harnesses](./coding-agents.md#harnesses)) with a known `Program` and usable head store holds saved grants across its sessions. Only sessions running that program may use them. The program is the matched code signature, or else the executable's kernel-reported path. Interpreted agents also include their entry. Node and Bun use `script:` with the resolved absolute script path, or `source:` with the SHA-256 of code passed through `-e` or `-p`. Python started as `-I -c {code}`, as Hermes' installer does, uses `source:` and that code's SHA-256.
  A relative script path, another option first, `-m`, a Node or Bun preload, loader or env-file option anywhere, a second `-e`, or Python without `-I` leaves the program unknown. A replaced script, `bunfig.toml` preload or `NODE_OPTIONS` can change code without changing this identity and is outside these checks.
- *Otherwise*, the agent session ([Agent harnesses](./coding-agents.md#harnesses)) or, outside a harness, the connection holds it, and it ends with them. The menu then offers only **Only this time** and **For 1 hour**.

`core/app/agentgrants.go` seals eligible saved grants into `desktop.json` (`sealedAgentGrants`). The JSON holds the harness ID and name, program, kind, vault and item IDs, field label, origin and expiry. It holds no vault or item names. `crypt.SealAgentGrants` uses XChaCha20-Poly1305 under `K_user` ([Keyset](./cryptography.md#keyset)), with AAD `hisar/v1/agent-grants` and the length-prefixed account ID. Only the unlocked account can create grants that open.

The sealed document includes a fresh random 32-byte head. `desktop/granthead` keeps the same head in a login keychain generic password item, service "Hisar agent grants", account `head`. A copy with its own `HISAR_DESKTOP_STATE` uses a service suffix. The store opens the keychain by its file path, not the search list. On Linux it keeps the head, base64, in a Secret Service item (GNOME Keyring, KWallet) with the same service and account, through the D-Bus API `core/localstate` keeps the Secret Key with.

A save deletes and adds the item, so its default access list trusts the creating Hisar. Reading the head from another program prompts for Keychain access. Another program can overwrite or delete it without asking, which only drops grants. A Secret Service has no per-program access list: any program of the user can read the head without a prompt, as it can the Secret Key, so a program that saved a copy of `desktop.json` and the head can restore both and revive grants revoked since. An overwritten head, decodable or not, matches no sealed head and drops grants, and so does a deleted one. The head is written before the state file, so a crash between writes drops grants rather than reviving older ones.

At unlock, Hisar compares the stored and sealed heads. An invalid sealed document, restored older copy, missing or unreadable head, or mismatch drops all saved grants. Without a usable head store (Linux without a Secret Service on the session bus, or a keychain or keyring that refuses access), the menu offers only **Only this time** and **For 1 hour**. The hour ends with the session or connection.

A grant ends at expiry, sign-out or **Revoke** under Settings → Developer tools → Coding agents → **Allowed without asking**. A session-scoped or connection-scoped grant also ends with that session or connection. Lock keeps grants. By default, none is usable while locked.

**Use Always permissions while Hisar is locked** is a device setting, off by default, shown only with a usable grant head store. When enabled, `lockSession` builds a `lockedGrantView` from the opened Always grants and values already decrypted in memory before wiping the session. Locking performs no network acquisition. Missing local data falls back to unlock. It keeps only granted field values, authenticator URIs and sign-in credentials, never account or vault keys. Reference forms are checked with the real resolver against the full decrypted inventory, preserving ambiguity, completeness and exact-ID precedence. One request must be fully covered by grants for the same live harness program. Hour, day, connection and list/search approvals do not qualify.

Hisar never writes the view to disk. This is not a promise about OS paging or immutable strings and returned copies. The view holds values as of the lock. Changes on another device take effect after the next unlock. Its owned byte slices are zeroed on unlock, switch-off, revocation, sign-out or account switch. Quitting loses the view, so a restart needs an unlock. Explicit locks follow the same rule. Picking **Always** in the approval dialog explains whether this switch permits locked use.

The Mac's duration summary uses the holder scope supplied by the command-line socket. It states the selected expiry, whether the grant survives sessions and restarts, and where to revoke it. For hour and day grants it says that locking pauses access without revoking them; for **Always** the lock note above says whether locked use is on.

Agent identity disclosure distinguishes a verified harness signature from a match by program name or path. For a path match, the Mac offers the kernel-reported executable and interpreted entry point in a keyboard-accessible disclosure, or says those details are unavailable. The host app's signature is labelled separately and never verifies the agent.

`cleanup-failed` revokes the sign-in grant for that login and origin. While locked, Hisar cannot rewrite one sealed grant without the account key, so it drops all saved grants. A failed removal while unlocked also drops the saved list. It clears the in-memory list and sealed state and attempts both head deletion and state save, even if one fails. A storage failure reaches the agent as a tool error with the cleanup warning. If both durable writes fail, disk state may still contain grants after an app restart. The running app does not reopen them.

A sign-in skips the dialog only when the harness instance still runs and exactly one candidate has a grant for the origin. While locked, only the opt-in view's Always grants qualify. Every grant is checked against request authorization. Lock, sign-out, another account, the command-line switch going off or session end invalidates authorization. A stale approval or grant lookup cannot authorize the request. Locked sign-ins also carry the view generation, so unlock, another lock, revoke or switch-off cannot revive an in-flight credential read.

Agent lookup, secret reads, sign-in preparation and entry, and saved-grant writes carry the app session epoch captured when the socket request arrives. They check it under the service mutex, in addition to authorization and approved-item identity. An explicit lock while already locked also ends that epoch. Unlocking cannot revive its request. Before returning an answer, the app checks the arrival epoch again and drops a result from an ended session. Cleanup-failure grant revocation still runs before a stale sign-in result is dropped.

**The transaction.** `Signer.Run` runs one sign-in at a time on the Mac; a call waits for its turn only after its approval, and only while its request lasts.

1. *Revalidate.* It reads the window again and refuses with "The window changed while the user was approving …", entering nothing and reading no secret, unless the window still belongs to the same process instance (PID and start time), the browser is the same row and still not debuggable, and the page shows a sign-in form whose frame has exactly the approved origin.
2. *Read the login.* Under the app's lock, the request must still run and authorization must hold. An unlocked item must have the approved revision, remain agent-visible and still match the origin. A locked request instead needs the same retained view generation and approved login at the exact origin. Otherwise Hisar refuses without entry. The password and `otpauth://` URI become `signin.Secret` values. Every `fmt` verb prints these as `‹concealed by hisar›`, and they refuse to marshal. Plaintext stays in the app and native driver, outside the agent protocol. The transaction also reveals values to parse the authenticator URI, split a generated code and compare character counts. A one-time code is generated for its step. A split field with a different box count stops the sign-in.
3. *Each step.* Chromium receives each part through `AXValue`, which fires input events. Go checks the process instance immediately before the native call. The native call rechecks window ownership, element ancestry and frame origins, and that a field read as secure is still secure. These are separate observations, not an atomic process-instance check. They do not eliminate a race between checks and browser action. After entry, a nonzero character count that differs from the entered value fails the step. Zero is inconclusive because a hidden page can read back empty. Hisar presses submit or posts Return with the last filled field focused.
4. *Await.* Hisar polls every 100 ms under a 15-second deadline after each submit, dismissing recognized save-password prompts. When fields disappear, another origin ends the call `stopped`. A next step on the approved origin continues it. After three seconds with no next step, the outcome is `submitted` after a password or code, or `stopped` after a username alone. A new field for a part not yet entered can continue the call in place. A form that retains submitted fields until the deadline, or asks again for a submitted password or code, ends `not-accepted`. Another origin needs a new call and its own approval or grant.

Lock and request cancellation stop the sign-in. Cleanup runs without the original cancellation, with a separate five-second timeout. Browser Accessibility calls can finish after either the 15-second post-submit deadline or the cleanup timeout. Neither is a strict wall-clock or retention bound.

**Cleanup and its evidence.** Hisar records each entered field and its document (`AXWebArea`). Cleanup retries window reads under its own timeout and reports the weakest evidence across the fields:

- `page-left` means the document containing a field left through navigation or window close.
- `fields-cleared` means Hisar cleared a field still in the tree and read back zero characters. This is not an independent check that the DOM value is empty.
- `fields-removed` means the field left the accessibility tree while its document stayed. The page may retain its value. Hisar also attempts to clear matching fields rebuilt by Chromium, but that does not strengthen this evidence.

The prompt watch lasts until 1.5 seconds after the last submit. The driver enumerates non-standard top-level AX windows and direct `AXSheet` children of standard browser windows. It does not recursively scan every popover or nested sheet. Only a prompt with an English "password" title or a secure field is recognized.

Hisar presses only the prompt's close control, identified by Chromium's view classes and its position near the top-right corner. It never presses Save, Update, Never or the eye, and never sends Escape. Chromium ignores a press during the double-click interval after a bubble appears, so the driver waits through that interval.

Evidence becomes `unverified` if a clear fails, a prompt remains open a second after first detection, prompt enumeration fails, or the window cannot be reread or belongs to another process. The outcome becomes `cleanup-failed`, revocation runs as described above, and the agent is told to stop and inform the user.

Chromium can stop exposing a page's accessibility tree while the browser window remains open. If this happens after entry and Hisar cannot verify cleanup, the agent receives `cleanup-failed` with `unverified` evidence. It must stop and tell the user to check the browser window, not retry sign-in.

A refusal after entry requires `page-left` or `fields-cleared`. Weaker evidence becomes `cleanup-failed`. An ordinary outcome can still carry `fields-removed`. Both `fields-removed` and `cleanup-failed` can leave values present after return, with no Hisar-enforced retention limit.

**What the agent receives.** `agent.signin`, feature `agent-sign-in`, returns `outcome`, cleanup evidence as `cleanup`, observed `website` and `browser`, and `login` metadata (`id`, `vaultId`, `vaultName`, `title`, `username`). `steps` lists the filled parts (`username`, `password`, `one-time code`) and whether each step was submitted. `message` tells the agent what to do next. Refusals use `sign-in-refused` with a full message ([troubleshooting](../developers/agent-sign-in.md#troubleshooting)).

`hisar mcp` returns structured content and message text, or a tool error, with no sign-in progress notifications. No password, one-time code or authenticator secret crosses the socket. An ended authorization keeps the `denied` protocol code for old clients, but current `hisar mcp` describes a stopped request, not a user denial.

**Channels a secret could reach the model.** Hisar does not send a sign-in password or one-time code to the agent. Browser entries, page-script copies and captures are separate channels. The table distinguishes checks and timeout mechanisms from deletion guarantees.

| Channel | Enforced | What remains |
|---|---|---|
| `sign_in`'s result, errors and progress | The result type has no value field; refusals are fixed sentences that name origins, window and process IDs, titles and usernames; no progress is sent. The value stays in the app process. | The login's title and username reach the model, as `search_items` already shows them. |
| `hisar mcp`'s stderr, which Hermes keeps in `logs/mcp-stderr.log` | Sign-in passwords, codes and authenticator secrets never reach `hisar mcp` or its stderr. The app can log grant-storage failures, not credential values. | None from Hisar's sign-in credential transport. |
| Hermes' or another harness's transcript, logs and caches | They receive only what `hisar mcp` returns. | A screenshot or accessibility capture the agent takes during the sign-in, which the harness keeps like any other (Hermes keeps captures in its cache). |
| cua-driver's arguments and recordings | Hisar never calls cua-driver; no value is ever a cua-driver argument. | A cua-driver recording (trajectory or video) that runs during the sign-in records what the screen and the accessibility tree show. |
| Screenshots and screen recording | Password entry requires `AXSecureTextField`, checked on observation and before writing. Hisar uses a 15-second post-submit deadline and separate five-second cleanup timeout. Accessibility calls may overrun them. | Browsers normally mask secure fields with dots, revealing length. A code remains visible while the page retains it. `fields-removed` and `cleanup-failed` can leave values after return with no enforced retention limit. Captures have no Hisar-enforced deletion limit. |
| Accessibility reads of the page | The driver never returns a field's text, only its character count. | Any accessibility client of the user, cua-driver's included, can read the fields while they hold the entry; what macOS and Chromium expose for a secure field is theirs. |
| DevTools protocol and the page's DOM | Remote-debugging switches and an accepting profile `DevToolsActivePort` are checked at inspection and after approval. A detected debuggable browser is refused. | Debugging enabled later, site scripts and profile extensions can read the page. Script copies have no Hisar-enforced deletion limit. |
| The page's show-password button | A field that is no longer secure before writing is refused. Hisar uses the step's submit control, not the page's reveal control. | A later reveal by the page or another tool call can expose the password. Hisar does not pause other calls, and cleanup is not guaranteed to remove the value. |
| The browser's offer to save the password | After submit, Hisar checks non-standard top-level AX windows and direct sheets of standard windows. It recognizes an English "password" title or secure field, presses only close, and reports `cleanup-failed` if a detected prompt persists. | Nested sheets, popovers outside that enumeration, and prompts with neither cue can remain undetected. Retained passwords have no enforced persistence bound. |
| The browser's form history | Hisar's page cleanup does not clear browser-owned profile storage. | In the measured run, Microsoft Edge retained a submitted one-time code after use in its profile's `Web Data` database, table `autofill_edge_field_values`. Brave and Chrome were not observed doing so in that run. This is browser storage, not agent output. |
| Clipboard | Sign-in never uses the clipboard. | None. |
| Phishing | The origin comes from the browser's own document URL, never from the agent; https only (http on loopback); every frame above the form has the same origin; logins match only their saved websites; the approval, the grant and every continued step are bound to that exact origin; each action rechecks the window, the process and the element's frame origins. | With **Only fill on the exact host** off, any host under the login's registrable domain matches, so a hostile subdomain of that domain gets the login. A site that serves an attacker's script on its own origin gets it too. |
| Approval reuse | A grant covers one login and exact origin. Saved grants require the same program and live harness instance. Scoped grants end with their session or connection. Sealed grants are bound to the Keychain head. `cleanup-failed` revokes the grant, dropping the saved list if necessary and surfacing storage failures. | Until revoked, a grant permits sign-in without asking. If both head deletion and state save fail, disk grants can survive restart, though the running app refuses them. A replaced script or changed environment such as `NODE_OPTIONS` is outside program-identity checks. |
| Self-approval | A click never approves: every agent dialog needs Touch ID, the master password or a phone answer, and the Touch ID reason names the origin, the username and the duration, restarting when they change. | None beyond what the user approves. |
| Hisar's own window | Out of scope. | An agent that drives Hisar's own window while Hisar is unlocked can reveal or copy what the window shows. |
| Code that runs as the user | Out of scope. | Any program of the user can read the browser through Accessibility, take screenshots, read the harness's files or drive the browser itself. |

**Local verification.** `make test-agent-sign-in` builds a throwaway desktop app and browser profiles. It requires the built-in display alone, with a visible Space and another non-fullscreen Space for the hidden-window refusal case. Browser launch coordinates and initial-frame admission use that display. The harness may activate its own apps and approvals; foreground application and mouse movement are not guarded. The runner temporarily disables only yabai's runtime `mouse_follows_focus` setting. Its cleanup trap restores the recorded value on every exit path and verifies the readback. It never edits yabai's configuration file. Production window behavior is unchanged. Approvals use Accessibility elements and key events posted to the dev app's PID. The driver uses a private socket with its cursor overlay disabled. Run the short Chrome dry run before full scenario runs.

The scripted Layer A client selects its owned browser window before each scenario rather than depending on whichever app was last in front. Owned browser windows are made floating and placed at the declared built-in-display frame before admission, so automatic tiling cannot override their launch geometry. No global window-manager rule is changed. The client retries a `sign_in` call at most once after the documented pre-entry refusal that the window shows no website or `about:blank`. Chromium can expose its window title before its page's accessibility tree appears. The retry follows the refusal's instruction to call again; it does not change production behavior or repeat entry. The table and each scenario's `pageRefusalRetries` report field record the retry count. Other refusals, transport errors, rejected passwords and `cleanup-failed` outcomes are never retried.

For real Hermes sessions, `AGENT_SIGN_IN_LAYER=B AGENT_SIGN_IN_BROWSERS=Chrome make test-agent-sign-in` runs the installed Hermes 0.22.2 launcher with a private `HOME` and `HERMES_HOME`. It reads the mode-600 Anthropic key file named by `AGENT_SIGN_IN_MODEL_ENV`, which defaults to `/tmp/hisar-e2e/model.env`. Before Settings connects Hermes, the harness verifies the login shell's config destination. A sandbox denies writes to the user's `.hermes` directory, whose config hash must remain unchanged. Computer use uses the installed CuaDriver in standard permission mode with overlays disabled. The runner starts a daemon at the disposable home's default socket because automatic app launch did not create that isolated endpoint in local verification. Hermes' own MCP client connects to that daemon. The harness runs `hermes computer-use status` and `doctor` before the scenarios. Each scenario requires real `computer_use` captures and Hisar's `sign_in` tool call. The wrong-password scenario also records a background resubmission to check cleared fields. The scanner includes Hermes' SQLite state, transcripts, logs, screenshots and recording artifacts. Cleanup deletes the private profile and its key copy. Delete the one-time input key file after the final run.

## Tool contract {#tool-contract}


`sign_in` is a tool of `hisar mcp`, with or without `--no-reveal`. Hisar for Mac and Linux answer it; the app announces the
`agent-sign-in` feature, and `hisar mcp` refuses the call on an app without it.

**Input.**

| Field | Type | Meaning |
|---|---|---|
| `pid` | integer, required | The browser process that owns the window, as cua-driver's `list_windows` reports it on the Mac (on Linux, the process that created the X window, as `xdotool getwindowpid` reports it). |
| `window_id` | integer, required | The macOS window ID (`CGWindowID`) of the browser window, or its X11 window ID on Linux. |
| `login` | string, optional | The item ID from `search_items`, for a site where the user has several accounts. Without it, Hisar offers every login saved for the website. |

Call it while the page shows its sign-in form. Do not type into the form first. Hisar replaces what the fields hold.

**Result.** The tool result's text is `message`, and its structured content is:

```json
{
  "outcome": "submitted",
  "cleanup": "page-left",
  "website": "https://tosunlab.com",
  "browser": "Brave Browser",
  "login": {
    "id": "019a3f4e-7b2c-7d10-9a51-2f6c8e4d1b07",
    "vaultId": "019a3f4e-1c05-7e2a-8f3b-6d0a9c2e5b11",
    "vaultName": "Personal",
    "title": "Tosun Lab",
    "username": "user@example.com"
  },
  "steps": [
    { "filled": ["username"], "submitted": true },
    { "filled": ["password"], "submitted": true }
  ],
  "message": "Hisar signed in to https://tosunlab.com as user@example.com and submitted it. Take a screenshot to see the page."
}
```

`website` is the origin Hisar read from the browser. `steps` lists each page Hisar submitted and the parts it entered on it:
`username`, `password` and `one-time code`.

| `outcome` | Meaning | What the agent does next |
|---|---|---|
| `submitted` | Hisar submitted a password or a one-time code, and the form left the page. | Take a screenshot to see where the site went. It may still ask for something Hisar does not fill. |
| `not-accepted` | The site kept its sign-in form after Hisar submitted a password or code, or asked for one again. The password or code may be wrong. | Tell the user. Do not retry. |
| `stopped` | After at least one submitted page, the page asks for something Hisar does not fill, or moved to another website. `message` says which ("the page moved to https://accounts.example"). | Handle the page, then call `sign_in` again when a username, password or one-time code field shows. Another website asks the user again. |
| `cleanup-failed` | Hisar could not confirm that what it entered is off the page. `cleanup` is `unverified`. | Stop, and tell the user to check the browser window. Do not call `sign_in` again. |

| `cleanup` | Meaning |
|---|---|
| `nothing-entered` | Hisar entered nothing. |
| `page-left` | Every field Hisar filled left with its document: the page navigated, or the window closed. |
| `fields-cleared` | Hisar cleared every field it filled that is still on the page, and each reads back empty. The others left with their documents. |
| `fields-removed` | The page removed a field Hisar filled but kept its document. Accessibility cannot show whether the page erased the value. |
| `unverified` | A clear failed, the browser's offer to save the password stayed open, or the window could not be read again or belongs to another process. Only with `cleanup-failed`. |

**Errors.** A refusal is a tool error (`isError`) with a message listed under [Refusal messages](#refusal-messages). Hisar refuses before entry, or
after cleanup reports `page-left` or `fields-cleared`. With weaker evidence, the outcome becomes `cleanup-failed` instead.
`fields-cleared` means a clear followed by zero read-back, not an independent check of the DOM. If grant revocation also fails
to persist, the tool returns an error with the cleanup warning and storage failure. Retry only when the message says to call
again. A user denial and `not-accepted` are final.

**Timing.** The call returns after approval and the sign-in, and sends no progress notifications. The dialog normally waits
60 seconds, or two minutes when the request is also sent to a phone. `hisar mcp` waits up to five minutes for the app.
Hisar uses a 15-second deadline after each submit and a separate five-second cleanup timeout. A browser Accessibility call can
finish after those deadlines. Give the tool call a timeout of at least five minutes.

**Repeating a call.** Each call reads the window anew and starts at the step the page shows; it carries nothing over from an
earlier call. A call on a page without a sign-in form enters nothing and refuses. A call that a grant covers runs without a
dialog only when the grant covers exactly one of the logins saved for the website; otherwise it asks. Hisar runs one sign-in at
a time on the Mac: a second call can be approved while the first runs, and its sign-in starts when the first one ends.


## Refusal messages {#refusal-messages}


The table quotes the messages the agent can relay. Braced placeholders stand for substituted values. `{id}` uses Go's quoted
string format, including escapes when needed.

| The agent gets | What to do |
|---|---|
| "Signing in to websites works only in Hisar for Mac and Linux." | Use Hisar for Mac or Linux; the phones do not sign in to websites. |
| "This Hisar app can't sign in to websites. Ask the user to update Hisar." | Update the Hisar app. |
| `Website sign-in is off in Hisar. Ask the user to turn on Hisar → Settings → Developer tools → Coding agents → Website sign-in.` | Turn on Website sign-in (above). |
| `Hisar can't fill browser windows yet: macOS hasn't given it the Accessibility permission. Ask the user to open Hisar → Settings → Developer tools → Coding agents → Website sign-in and allow it.` | Turn on Hisar in System Settings → Privacy & Security → Accessibility. |
| `Hisar can't read browser windows: this session has no X11 display with the XTest and X-Resource extensions, or no accessibility bus. Website sign-in on Linux needs an X11 session, or a browser running under XWayland.` | Linux: use an X11 session, or a browser under XWayland. |
| `{browser} was started without accessibility, so Hisar can't read its pages. Ask the user to quit it and start it again with {command}, then call sign_in again.` | Linux: quit the browser and start it with the command shown ([On Linux](../developers/agent-sign-in.md#linux)). |
| `pass the pid and window_id of the browser window from list_windows` | Supply a positive process ID and a nonzero window ID from `list_windows`. |
| "Process {pid} has no window {window_id}. Get the current pid and window_id from list_windows." | The window closed or the IDs are old; the agent lists the windows again. |
| "Process {pid} has no window {window_id}. Get the current pid and X11 window ID from your window tool (for example xdotool getactivewindow, then xdotool getwindowpid)." | Linux: the window closed, the IDs are old, or the window is a native Wayland one. |
| `Window {window_id} is not the active window, or it is minimized: Hisar signs in only in the window in front. Bring it to the front, then call sign_in again.` | Linux: bring the window to the front, then call again. |
| `Window {window_id} is on another Space (or minimized), where Hisar can't read the page. Bring it to the current Space with focus_app or bring_to_front, then call sign_in again.` | Bring the window to the current Space, then call again. |
| `Hisar couldn't read window {window_id} in full: the browser didn't answer in time, or the page is too large. Wait until the page has loaded and call sign_in again.` | Wait until the page has loaded, then call again. |
| "Window {window_id} belongs to {app}, not a browser Hisar signs in with. Hisar supports Brave Browser, Google Chrome and Microsoft Edge." | Use a window of one of those browsers. On Linux the list is Google Chrome, Chromium, Brave and Microsoft Edge, installed by their packages. |
| `{browser} was started with remote debugging, so any program on this Mac (this computer, on Linux) could read what Hisar types into its pages. Hisar won't sign in there. Use a browser window that was started normally.` | Quit the browser and start it normally, or use another browser window. |
| `The window shows {address}, not a website. Open the site's sign-in page and call sign_in again.` | Open the site's sign-in page first. |
| `The window shows a page that is not a website. Open the site's sign-in page and call sign_in again.` | Open the site's sign-in page first. |
| "The page is {website}. Hisar signs in only on https pages." | Use the site's https address. |
| `The sign-in form comes from {form_origin} inside a page of {top_origin}. Open {form_origin} itself and call sign_in again.` | Open the framed sign-in page on its own. |
| `Hisar found no username, password or one-time code field on {website}. Open the sign-in page, wait until its form shows, and call sign_in again.` | Wait until the form shows. On a page that is already signed in, nothing is left to do. |
| "This page has more than one password field, as sign-up and change-password forms do. Hisar fills sign-in forms only." | You fill that form. |
| "The password field on {website} is not a real password input, so the password would show on screen. Hisar won't fill it." | You sign in on that site. |
| `The page on {website} asks for {what}, which Hisar doesn't fill with this login. Handle it, then call sign_in again if a username, password or one-time code field shows.` | The login lacks what the first page asks for. Handle that page. |
| `No login in the vaults available to agents is saved for {website}. Ask the user to add one in Hisar or make its vault available to agents. Don't ask for the password.` | Add the website to a login, or make its vault available to agents. |
| `No login available to agents has the ID "{id}". Find the login with search_items, or leave out login.` | Find the login with `search_items` or leave out `login`. |
| `“{title}” is saved for {websites}, but the page is {website}. Hisar only signs in on a login's saved websites.` | The named login is not saved for this website. |
| `The window changed while the user was approving: it now shows {page}. Hisar entered nothing. Call sign_in again if the sign-in page is back.` | Return to the sign-in page, then call again. |
| `“{title}” changed while the user was approving, or its vault is no longer available to agents. Hisar entered nothing. Call sign_in again.` | Call again. The dialog shows the login as it is now. |
| `The sign-in request ended before Hisar entered anything. Call sign_in again if the agent still needs it.` | Call again if the agent still needs it. |
| `Hisar couldn't enter the login into the page, and cleared what it had entered. Reload the sign-in page and call sign_in again.` | Reload the sign-in page, then call again. |
| "The sign-in was interrupted (Hisar locked, the agent session ended or the request was cancelled). Hisar cleared what it had entered." | Unlock Hisar or restart the agent, then call again. |
| `The user denied access in Hisar.` | You denied it. The agent does not retry. |
| `Hisar stopped the request because it locked or signed out, or the agent session ended.` | Unlock or sign in to Hisar, or start a new agent session. This is not a user denial. |
| `The user did not answer Hisar's approval dialog in time.` | Answer before the dialog's deadline, normally 60 seconds, or two minutes when the request is also sent to a phone. |
| "Hisar is locked. Ask the user to unlock the Hisar app." | Unlock Hisar, then call again. |
| "Hisar is not signed in. Ask the user to sign in to the Hisar app." | Sign in to the Hisar app. |
| `Hisar is not available: {error}. Ask the user to open the Hisar app and to keep Settings → Developer tools → “Let the command-line tool use Hisar” on.` | Open Hisar and turn on the named setting. |
| `The Hisar app does not let the command-line tool use it. Ask the user to turn on Settings → Developer tools → “Let the command-line tool use Hisar”.` | Turn on the named setting. |
| `{cleanup_message} Hisar could not save the grant revocation: {error}. Stop, and tell the user to check Hisar and the browser window.` | Cleanup failed and revocation hit a storage error. Stop and check both windows. `{cleanup_message}` is the full cleanup-failed message. |

Next: [Decisions](./decisions.md).
