---
sidebar_label: "Browser extension"
---

# Browser extension internals

How the MV3 extension is laid out, and how it saves, pairs, fills and copies, for people working on it.

MV3 extension for Chromium browsers and Firefox 140 and later that fills and saves logins, fills cards, identities and addresses, and browses every vault from its popup, through the Hisar desktop app over native messaging. The protocol, matching and frame rules are in [The browser extension](../../security/browser-extension.md). The extension holds no keys and does no crypto.

The manifest's `key` gives the fixed ID `mmipiffoogblblocokimpemdopmdjghf`, both unpacked and from the store. In Firefox the add-on's ID is `extension@tryhisar.com` (`browser_specific_settings.gecko.id`). The native host `com.tryhisar.hisar` allows only these IDs.

## Layout

```
public/manifest.json      MV3 manifest (version must equal package.json)
popup.html, inline-menu.html, passkey-prompt.html
src/background/           service worker: native port (native-client.ts), popup/content handlers (controller.ts, router.ts),
                          frame rule (frames.ts), save offers (save.ts), chrome.storage.local (storage.ts)
src/content/              content script (all frames): form detection, fill, submit capture; no save confirmation UI;
                          payment forms (card-detection.ts, card-fill.ts), personal details (identity-detection.ts, identity-fill.ts),
                          the search boxes no detector may take (search-field.ts)
src/content/inline-menu/  inline icon and menu frame placement, eligibility, keyboard, clickjacking checks
src/inline-menu/          the menu page shown in the iframe under a login field (inline-menu.html)
src/content/passkey/      passkeys ([Passkeys (WebAuthn)](../../security/passkeys.md)): the MAIN-world navigator.credentials wrapper with PRF, the signal methods
                          and getClientCapabilities (passkey-main.js), the isolated-world bridge and prompt frame (passkey-content.js)
src/background/passkey*.ts  passkey requests: sender origin, option checks, prompt sessions over ports
src/passkey-prompt/       the passkey prompt page shown in the iframe (passkey-prompt.html)
src/popup/                Vue popup: pairing, desktop unavailable, signed out, locked (master password), the vault (VaultView: search,
                          categories, ItemDetail, NewItemView), cards, identities and addresses, generator, settings
tools/                    fake native host, its registration script, packaging, the Firefox build (build-firefox.mjs) and the
                          pinned Firefox the Firefox tests run (install-test-firefox.mjs)
end-to-end/               Playwright tests and screenshot capture
end-to-end-firefox/       Firefox tests, through geckodriver and WebDriver BiDi
```

The build runs Vite four times: once for the popup, the inline menu and passkey prompt pages and the service worker (an ES module), and once each for the content script and the two passkey content scripts as single IIFE files, because content scripts cannot be modules. The bundles target Chrome 116 and Firefox 140 both. `tools/build-firefox.mjs` then copies `dist` to `dist-firefox` with the Firefox manifest, derived from Chrome's: the add-on ID and `strict_min_version`, the background as an event page, no `offscreen` permission or dynamic resource URLs, and the `update_url`. Icons come from `assets/logo/png` (rendered by `scripts/render-logo.sh`).

## Save and update submitted logins

After submitting a new or changed login, open Hisar from the toolbar's `+` badge.
The popup shows the site, login, username, destination vault, and access scope.
New logins default to Personal. You can edit the title and username or deliberately select another writable vault.
Choose **Save login** or **Update password** to write the reviewed candidate.
**Not now** discards it. **Never for this site** suppresses later candidates for that origin.

The page receives no password-dependent save UI or comparison result.
Page clicks cannot authorize credential updates. The popup is not web-accessible and cannot be embedded by the page.
Each new submission replaces the earlier candidate, including an unchanged password.
A candidate can follow one same-origin submission navigation within ten seconds, but a subsequent navigation discards it.
Candidates expire after two minutes and disappear when the worker restarts or the tab closes.
If the popup cannot reach Hisar while reviewing a candidate, the candidate waits until its two-minute deadline.
Lock, account changes, and pairing replacement invalidate the native confirmation.
A failed save needs a fresh submission and another explicit confirmation.

The app advertises `save-confirmation` for `logins.prepare`, `logins.review`, and context-bound `logins.save`.
`logins.prepare` names the submission's tab, and the app keeps one save context per tab, so a page that submits again and again retires its own earlier contexts.
Legacy `logins.check` and saves without a context are refused. Update both the app and extension for submitted-login saves.
Manual popup item creation and filling remain available independently of this feature.

## Pair with Hisar

Unlock Hisar before pairing. Both pairing start and completion require the same unlocked account session.
If Hisar locks or the account changes, start pairing again after unlocking.

## Inline menu

When a username or password field of a login form gets the focus, a Hisar icon appears inside the field's right edge, and a menu opens under the field.

- **Menu contents:** matching logins, a suggested password on sign-up forms, or what to do when Hisar is not paired, locked or not running.
- **Addresses:** in a field of an address form (by its `autocomplete` token, or two address fields found by their labels), the menu offers Hisar's addresses and identities with an address, and fills the empty fields of that form's shipping or billing group. Only with a Hisar app that announces addresses.
- **One-time codes:** in a two-factor field (`autocomplete="one-time-code"`, or a field named or labelled like otp, 2fa or verification code), and in a code split into one-character boxes, the menu offers the codes of the matching logins and fills the chosen one.
- **Settings:** the popup's settings (the sliders button in the header) turn the icon off, or open the menu only on a click on the icon or the down arrow.
- **When a fill does not work:** the menu stays open and says why. A fill from the keyboard shortcut or the right-click menu shows its reason in the page for a few seconds. To see more, turn on **Fill diagnostics** in the settings and open the page's console (Console, Verbose level): each fill logs the forms Hisar found, the fields it chose and whether each kept its value, never the values themselves.
- **Isolation:** the menu is an extension page in an iframe, so the page never sees login titles or usernames.
- **Clickjacking checks:** the menu fills only after it has been visible and uncovered for 300 ms. [The browser extension](../../security/browser-extension.md) describes these checks.

## Copying

The popup copies usernames, passwords and generated passwords itself, with `navigator.clipboard.writeText`. It gets a password from the service worker, which asks the desktop with the tab's URL. A focused extension page may write to the clipboard without a clipboard permission.

After filling a login that has a one-time password, the service worker copies the current code, so the code is ready for the next page: in Chrome through an offscreen document, because the service worker has no clipboard, and in Firefox from the background event page itself. The popup shows the code with a countdown and copies it too.

The extension does not clear the clipboard afterwards: a copied value stays until something else is copied. The desktop app still clears what it copies itself after 90 s.

## In Firefox

The same code runs in Firefox, with these differences:

- **Frame rule:** Firefox 140 has no `location.ancestorOrigins`, so the frames' origins are read from each parent; a parent of another origin cannot be read and counts as `null`, so the rule fails closed.
- **Save offers:** Firefox gives no `documentId`; the content script names its document with a random token, which the background asks the frame for again before it offers to save.
- **Clickjacking checks:** Firefox has no IntersectionObserver v2, so only the content script's visibility check runs before a fill.
- **Passkeys:** handled in the top frame and frames of its origin; Firefox has no `document.permissionsPolicy`, so a cross-origin frame's request goes to Firefox's own WebAuthn.
- **Website access:** Firefox lets the user take the add-on's access to websites back; the popup then asks for it again.

Next: [Hisar copy glossary](../copy.md).
