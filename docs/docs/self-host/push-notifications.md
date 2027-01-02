---
title: "Push notifications and the push relay"
description: "How your server notifies iPhones through Hisar's push relay, what the relay and Apple see, and how to turn it off or run your own."
---

# Push notifications and the push relay

How your server notifies iPhones of approval requests, sign-ins and invitations, what the services in between can see, and how to change it.

The iPhone app gets a notification when your Mac asks it to [approve something](../everyday/approve-on-iphone.md), when a device signs in to the account, and when someone shares with you. Notifications never include vault contents or the contents of approval requests.

## How it works

Apple delivers notifications only from a server that holds the app's Apple push key. So by default your server sends each notification through **Hisar's push relay** at `https://push.tryhisar.com`, which holds Apple's key for the official app. You need no Apple account.

| Who | Sees |
|---|---|
| Your server | A relay handle for each iPhone and the kinds of notification it wants, not the Apple push token |
| Hisar's push relay | The Apple push token inside the handle, the kind of notification (approval, security or sharing), when it is sent, and connection information such as your server's IP address |
| Apple | The push token, the kind, the timing and the size |

Details such as the sender of a sharing invitation are encrypted to the phone. Relay requests don't identify the account.

## Turn it off

Open the dashboard's **Settings → Push notifications** and empty the relay field, or set `HISAR_PUSH_RELAY_URL=off` in `hisar.env` and restart. iPhones then get no notifications: approval requests still appear when you open Hisar on the phone.

## Run your own relay

Running your own relay replaces Hisar's only for an iPhone app you build and sign yourself, with your own Apple push key: the App Store app accepts notifications signed with Hisar's key only.

1. Build and sign the iPhone app under your own team (see [Build from source](../contribute/build-from-source.md#iphone)), with Push Notifications enabled.
2. Create an APNs Auth Key (`.p8`) in your Apple developer account.
3. Run `hisar-server push-relay` on a host with HTTPS in front, with a sealing key of 32 random bytes in base64 and your APNs credentials:

   ```sh
   openssl rand -base64 32 > push-relay-sealing-key
   HISAR_PUSH_RELAY_APNS_KEY_FILE=AuthKey_ABC123.p8 \
   HISAR_PUSH_RELAY_APNS_KEY_ID=ABC123 \
   HISAR_PUSH_RELAY_APNS_TEAM_ID=TEAM123456 \
   HISAR_PUSH_RELAY_APNS_TOPIC=com.example.hisar \
   hisar-server push-relay
   ```

4. Set your server's **Settings → Push notifications** relay URL, or `HISAR_PUSH_RELAY_URL`, to the relay's HTTPS address.

The relay's variables are in the [Configuration reference](./configuration.md#the-push-relays-variables). How handles are sealed and what each push carries: [Push notifications](../security/server.md#push-notifications).

Next: [The admin dashboard](./admin-dashboard.md).
