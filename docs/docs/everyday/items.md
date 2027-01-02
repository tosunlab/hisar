---
title: "Cards, identities, notes and other items"
description: "The item types Hisar keeps, what each holds, and how to organize items with vaults, tags, favorites and icons."
---

# Cards, identities, notes and other items

The kinds of items Hisar keeps besides logins, and the ways to find them again.

## Item types

Choose the type with **+** in a vault (the Mac's **+** menu, the iPhone's **+**), or `hisar add --type <type>`.

| Type | What it holds | `--type` |
|---|---|---|
| **Login** | Username, password, websites, one-time code, passkeys | `login` |
| **Secure note** | A title and notes, such as recovery codes or a door code | `secure-note` |
| **Credit card** | Cardholder, number, type, expiry, security code, PIN, billing address | `credit-card` |
| **Identity** | Name, birth date, email, phone, address, passport, driver's license and national ID numbers | `identity` |
| **Address** | Street (several lines), city, region, postal code, country | `address` |
| **API credential** | Service, key ID, secret, host, expiry | `api-credential` |
| **Software license** | Product, version, license key, licensed-to name and email, purchase date, download URL | `software-license` |
| **Server** | Host and port, username, password, one-time code, admin console, a linked SSH key | `server` |
| **Database** | Engine, host and port, database, username, password, options; Hisar builds the **Connection string** | `database` |
| **SSH key** | An Ed25519 or RSA private key, used by the [SSH agent](../ssh-and-git/ssh-agent.mdx) | the app only |

Every type also has notes and **Other fields**, your own fields, each of which can be a **Secret**: hidden until you reveal it.

Notes on a few of them:

- **Cards** format the number and expiry as you type, and warn about a number that fails its checksum or an expired card, but save anyway. Lists show only the type and last four digits.
- **Identities, cards and addresses** fill forms in the browser: an address field's menu offers your addresses and identities with an address, and the extension's popup has an **Addresses** tab.
- **API credentials and databases** fit secret references: `STRIPE_KEY=hisar://Work/Stripe/secret` in a `.env` file works with [`hisar run`](../developers/secrets-in-commands.md). A database's connection string follows a changed password.
- **Servers** fill their username and password on the admin console in the browser.
- A login with only notes and custom fields, such as one imported from another manager, offers **Convert to secure note**.

## Keep things findable

- **Vaults** hold items. **Personal** is yours alone, and the browser and phone save new logins there. Create more vaults to separate work from home, or to [share](./share-a-vault.mdx).
- **Favorites** collect items from every vault at the top of the sidebar and of Vaults. Use **Add to Favorites** (⌘D on the Mac) or the star. Only you see your favorites, on all your devices.
- **Tags** group items across vaults; `hisar ls --tag <tag>` lists them.
- **Search** finds items by title, username, website and type-specific fields, such as a card's last digits or a server's `host:port`.
- **Icons:** click the tile beside an item's title in the editor to choose one of 30 presets in a color, or upload an image. Logins without one show their website's icon, which each device fetches from the website itself; **Settings → General → Show website icons** turns that off on the Mac, and **Settings → Appearance → Show website icons** on the iPhone.

Right-click an item in the Mac's list for **Copy** of its main values, **Open website**, **Share link…**, **Duplicate**, **Move to…** another vault and **Delete…**.

Next: [Attachments](./attachments.mdx).
