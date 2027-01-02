---
title: "One-time codes"
description: "Keep two-factor one-time codes in your logins and fill or copy them."
---

# One-time codes

Keep a site's two-factor one-time codes in its login, so Hisar fills or copies the code right after the password.

## Add a one-time code to a login

When a website turns on two-factor authentication, it shows a QR code and, usually, a setup key as text (or an `otpauth://` link).

1. Open the login in Hisar and choose **Edit**.
2. Paste the setup key or the `otpauth://` link into **One-time code setup key** on the Mac, or **One-time code** on the iPhone.
3. Save. The login now shows the current code and how long it is valid.
4. Type the current code into the website to finish turning on two-factor authentication.

If Hisar says "The one-time code could not be read.", copy the setup key again, or use the `otpauth://` link.

The setup key is a secret: it stays hidden in the editor until you reveal it. Keep the website's recovery codes too, for example in a [secure note](./items.md).

## Use the code

- **Browser:** after the extension fills a login that has a one-time code, it copies the current code, so you paste it on the next page. In a code field, the in-field menu also offers the codes of the matching logins. The popup shows the code with a countdown.
- **iPhone:** AutoFill offers the code in a code field. A password suggestion that also copies a code says "Also copies a one-time code for the next step".
- **Mac:** click the code in the login to copy it.
- **Command line:** `hisar read hisar://Personal/GitHub/otp` prints the current code; `hisar get GitHub -f code` too.

Copied codes are cleared from the clipboard after 90 seconds.

## One place for both factors?

Keeping the password and the one-time code in the same login is convenient, and still stops attackers who only have your password, such as from a breach of another site. It doesn't add a second factor against someone who can open your vaults. For accounts where that matters, such as your email, keep the code in a separate authenticator.

Next: [Cards, identities, notes and other items](./items.md).
