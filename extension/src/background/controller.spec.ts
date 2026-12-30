import { describe, expect, it } from "vitest";
import type { ExtensionStorage } from "./storage";
import { createHarness, emptyProbe, expectHisarError } from "./testing";

// holdNextTokenRead makes the next read of the pairing token wait for the token the test hands back, so a test can pair the
// browser again while a request is between reading the token and sending.
function holdNextTokenRead(storage: ExtensionStorage): (token: string | undefined) => void {
  const getToken = storage.getToken.bind(storage);
  let release!: (token: string | undefined) => void;
  const held = new Promise<string | undefined>((resolve) => (release = resolve));
  let isHeld = false;
  storage.getToken = () => {
    if (isHeld) return getToken();
    isHeld = true;
    return held;
  };
  return release;
}

describe("popup state", () => {
  it("is desktop-unavailable when the native host cannot be started", async () => {
    const harness = createHarness({ isHostMissing: true });
    expect(await harness.controller.getPopupState()).toEqual({
      view: "desktop-unavailable",
      errorMessage: "Specified native messaging host not found.",
    });
  });

  it("is desktop-unavailable when the host reports that the app is not running", async () => {
    const harness = createHarness({ state: { isDesktopUnavailable: true } });
    expect((await harness.controller.getPopupState()).view).toBe("desktop-unavailable");
  });

  it("is not-paired before pairing and signed-out when the desktop is signed out", async () => {
    expect((await createHarness().controller.getPopupState()).view).toBe("not-paired");
    expect((await createHarness({ state: { state: "signed-out" } }).controller.getPopupState()).view).toBe("signed-out");
  });

  it("follows the desktop state after pairing", async () => {
    const harness = createHarness({ state: { isOffline: true } });
    await harness.pair();
    expect(await harness.controller.getPopupState()).toEqual({ view: "unlocked", email: "alex@example.com", isOffline: true, isAddressFillAvailable: true, isCardFillAvailable: true, isIdentityFillAvailable: true, isVaultAvailable: true, isCreateAvailable: true, isPasswordUnlockAvailable: true, isSaveConfirmationAvailable: true, isPassphraseAvailable: true });
    harness.state.state = "locked";
    expect((await harness.controller.getPopupState()).view).toBe("locked");
  });

  it("drops the token and asks to pair again when the desktop forgot this browser", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.allPairing = [];
    expect((await harness.controller.getPopupState()).view).toBe("not-paired");
    expect(await harness.storage.getToken()).toBeUndefined();
  });

  it("drops the token when hello says the browser is not paired", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.allPairing = [];
    expect((await harness.controller.getPopupState(true)).view).toBe("not-paired");
    expect(await harness.storage.getToken()).toBeUndefined();
  });

  it("asks over an open connection only when told to, so a check never starts the host", async () => {
    const harness = createHarness();
    await harness.pair();
    expect((await harness.controller.getPopupState(false, true)).view).toBe("unlocked");
    const controller = harness.restartServiceWorker();
    const requestCount = harness.allRequest.length;
    expect((await controller.getPopupState(false, true)).view).toBe("desktop-unavailable");
    expect(harness.allRequest).toHaveLength(requestCount);
  });

  it("does not connect when the open connection closes while it asks", async () => {
    const harness = createHarness();
    await harness.pair();
    expect((await harness.controller.getPopupState(false, true)).view).toBe("unlocked");
    const token = await harness.storage.getToken();
    const release = holdNextTokenRead(harness.storage);
    const asking = harness.controller.getPopupState(false, true);
    await Promise.resolve();
    harness.restartServiceWorker();
    const requestCount = harness.allRequest.length;
    release(token);
    expect((await asking).view).toBe("desktop-unavailable");
    expect(harness.allRequest).toHaveLength(requestCount);
  });
});

describe("pairing", () => {
  it("sends the instance ID and browser name and stores the token", async () => {
    const harness = createHarness();
    await harness.pair();
    const token = await harness.storage.getToken();
    expect(token).toMatch(/^[0-9a-f]{64}$/);
    expect(harness.allRequest.find((request) => request.type === "pair.start")).toMatchObject({ instanceID: "instance-1", browser: "Chrome" });
    expect(harness.state.allPairing.map((pairing) => pairing.instanceID)).toEqual(["instance-1"]);
  });

  it("accepts a code typed with a space", async () => {
    const harness = createHarness();
    await harness.controller.startPairing();
    await harness.controller.finishPairing("123 456");
    expect(await harness.storage.getToken()).toBeDefined();
  });

  it("reports pairing-failed for a wrong code", async () => {
    const harness = createHarness();
    await harness.controller.startPairing();
    await expectHisarError(harness.controller.finishPairing("000000"), "pairing-failed");
    expect(await harness.storage.getToken()).toBeUndefined();
  });

  it("rejects a malformed code without asking the desktop", async () => {
    const harness = createHarness();
    await expectHisarError(harness.controller.finishPairing("12345"), "invalid-request");
    expect(harness.getRequestTypes()).not.toContain("pair.finish");
  });
});

describe("unlock", () => {
  it("asks the desktop to unlock; the state changes once the user unlocks", async () => {
    const harness = createHarness({ state: { state: "locked" } });
    await harness.pair();
    await harness.controller.unlock();
    expect((await harness.controller.getPopupState()).view).toBe("locked");
    harness.advanceTime(1000);
    expect((await harness.controller.getPopupState()).view).toBe("unlocked");
  });
});

describe("logins", () => {
  it("matches logins for the tab's URL", async () => {
    const harness = createHarness();
    await harness.pair();
    const result = await harness.controller.matchLogins(1);
    expect(result.url).toBe("https://example.com/login");
    expect(result.allLogin.map((login) => login.title)).toEqual(["Example"]);
  });

  it("does not ask the desktop for pages that are not web pages", async () => {
    const harness = createHarness({ tabUrl: "chrome://settings/" });
    await harness.pair();
    expect((await harness.controller.matchLogins(1)).allLogin).toEqual([]);
    expect(harness.getRequestTypes()).not.toContain("logins.match");
  });

  it("reports locked when the desktop is locked", async () => {
    const harness = createHarness({ state: { state: "locked" } });
    await harness.pair();
    await expectHisarError(harness.controller.matchLogins(1), "locked");
  });

  it("gives the popup the password for copying, checked against the tab's URL", async () => {
    const harness = createHarness();
    await harness.pair();
    expect(await harness.controller.getPasswordForTab(1, "vault-personal", "item-example")).toBe("correct horse battery staple");
    expect(harness.allRequest.find((request) => request.type === "logins.fill")).toMatchObject({ url: "https://example.com/login" });
  });

  it("generates passwords with the requested options", async () => {
    const harness = createHarness();
    await harness.pair();
    const password = await harness.controller.generatePassword({ length: 32, digits: false, symbols: false });
    expect(password).toMatch(/^[a-zA-Z]{32}$/);
  });

  it("generates passphrases with the requested options, and only from an app that announces them", async () => {
    const harness = createHarness();
    await harness.pair();
    const generated = await harness.controller.generatePassphrase({ words: 4, separator: ".", capitalize: true });
    expect(generated.passphrase).toMatch(/^[A-Z][a-z]+(\.[A-Z][a-z]+){3}$/);
    expect(generated.entropyBits).toBeCloseTo(4 * Math.log2(7776));
    expect(harness.allRequest.find((request) => request.type === "passphrase.generate")).toMatchObject({ words: 4, separator: ".", capitalize: true });

    const older = createHarness({ state: { features: ["addresses"] } });
    await older.pair();
    expect((await older.controller.getPopupState()).isPassphraseAvailable).toBe(false);
    await expect(older.controller.generatePassphrase({})).rejects.toMatchObject({ code: "invalid-request", message: "Update the Hisar app to generate passphrases" });
    expect(older.allRequest.some((request) => request.type === "passphrase.generate")).toBe(false);
  });
});

describe("fill and the frame rule", () => {
  const top = { frameId: 0, url: "https://example.com/login", origin: "https://example.com", allAncestorOrigin: [] };
  const sameOriginFrame = { frameId: 4, url: "https://example.com/embedded-login", origin: "https://example.com", allAncestorOrigin: ["https://example.com"] };
  const crossOriginFrame = { frameId: 7, url: "https://example.org/login", origin: "https://example.org", allAncestorOrigin: ["https://example.com"] };

  it("fills the top frame and asks the desktop with its URL", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.fillLogin(1, "vault-personal", "item-example");
    expect(harness.allRequest.find((request) => request.type === "logins.fill")).toMatchObject({ url: "https://example.com/login" });
    const fillMessage = harness.allFrameMessage.find((entry) => entry.message.type === "content.fillLogin");
    expect(fillMessage).toEqual({
      frameId: 0,
      message: { type: "content.fillLogin", expectedOrigin: "https://example.com", username: "alex@example.com", password: "correct horse battery staple" },
    });
  });

  it("fills a same-origin frame with the focused login field and never touches cross-origin frames", async () => {
    const harness = createHarness({
      allFrame: [top, sameOriginFrame, crossOriginFrame],
      allProbe: {
        0: emptyProbe,
        4: { ...emptyProbe, hasLoginForm: true, hasFocusedField: true, hasFocusedLoginField: true },
        7: { ...emptyProbe, hasLoginForm: true, hasFocusedLoginField: true },
      },
    });
    await harness.pair();
    await harness.controller.fillLogin(1, "vault-personal", "item-example");
    expect(harness.allRequest.find((request) => request.type === "logins.fill")).toMatchObject({ url: "https://example.com/embedded-login" });
    expect(harness.allFrameMessage.filter((entry) => entry.message.type === "content.fillLogin").map((entry) => entry.frameId)).toEqual([4]);
    expect(harness.allFrameMessage.some((entry) => entry.frameId === 7)).toBe(false);
  });

  it("refuses when only a cross-origin frame has a login form", async () => {
    const harness = createHarness({
      allFrame: [top, crossOriginFrame],
      allProbe: { 0: emptyProbe, 7: { ...emptyProbe, hasLoginForm: true } },
    });
    await harness.pair();
    await expectHisarError(harness.controller.fillLogin(1, "vault-personal", "item-example"), "not-found");
    expect(harness.getRequestTypes()).not.toContain("logins.fill");
    expect(harness.allFrameMessage.some((entry) => entry.frameId === 7)).toBe(false);
  });

  it("refuses to fill on pages that are not web pages", async () => {
    const harness = createHarness({ tabUrl: "chrome://newtab/" });
    await harness.pair();
    await expectHisarError(harness.controller.fillLogin(1, "vault-personal", "item-example"), "not-found");
  });

  it("passes on the desktop's no-match when the item is for another site", async () => {
    const harness = createHarness({ tabUrl: "https://example.net/login" });
    await harness.pair();
    await expectHisarError(harness.controller.fillLogin(1, "vault-personal", "item-example"), "no-match");
    expect(harness.allFrameMessage.some((entry) => entry.message.type === "content.fillLogin")).toBe(false);
  });

  it("injects the content script into tabs that were open before the extension was installed", async () => {
    const harness = createHarness({ allProbe: { 0: "no-content-script" } });
    await harness.pair();
    await harness.controller.fillLogin(1, "vault-personal", "item-example");
    expect(harness.getInjectionCount()).toBe(1);
  });

  it("injects the content script into a frame without it while other frames answer, and fills the login there", async () => {
    const harness = createHarness({
      allFrame: [
        { frameId: 0, url: "https://example.com/", origin: "https://example.com", allAncestorOrigin: [] },
        { frameId: 3, url: "https://example.com/sign-in", origin: "https://example.com", allAncestorOrigin: ["https://example.com"] },
      ],
      allProbe: { 0: emptyProbe, 3: "no-content-script" },
    });
    await harness.pair();
    await harness.controller.fillLogin(1, "vault-personal", "item-example");
    expect(harness.getInjectionCount()).toBe(1);
    expect(harness.allFrameMessage.find((entry) => entry.message.type === "content.fillLogin")?.frameId).toBe(3);
  });

  it("puts the account the site's previous step took first on its password step, in this tab only", async () => {
    const harness = createHarness();
    harness.state.allLogin.push({ ...harness.state.allLogin[0], itemID: "item-work", title: "Work", username: "work@example.com" });
    await harness.pair();
    expect((await harness.controller.matchLogins(1)).allLogin[0].itemID).toBe("item-example");
    await harness.controller.handleUsernameSubmitted(1, "https://example.com/identifier", "Work@Example.com");
    expect((await harness.controller.matchLogins(1)).allLogin.map((login) => login.itemID)).toEqual(["item-work", "item-example"]);
    expect((await harness.controller.matchLoginsForUrl("https://example.com/", 2))[0].itemID).toBe("item-example");
    await harness.controller.fillFirstLogin(1);
    expect(harness.allFrameMessage.find((entry) => entry.message.type === "content.fillLogin")?.message).toMatchObject({ username: "work@example.com" });
  });

  it("says the page did not keep the login when the form was found but nothing stayed filled", async () => {
    const harness = createHarness({ fillOutcome: { filledUsername: false, filledPassword: false } });
    await harness.pair();
    await expect(harness.controller.fillLogin(1, "vault-personal", "item-example")).rejects.toThrow("The page did not keep the login. Click the field and try again");
  });

  it("fills the first match for the keyboard shortcut", async () => {
    const harness = createHarness();
    harness.state.allLogin.push({ ...harness.state.allLogin[0], itemID: "item-aardvark", title: "Aardvark", username: "first" });
    await harness.pair();
    await harness.controller.fillFirstLogin(1);
    const fillMessage = harness.allFrameMessage.find((entry) => entry.message.type === "content.fillLogin")?.message;
    expect(fillMessage).toMatchObject({ username: "first" });
  });

  it("puts the login filled most recently first, for the popup, the inline menu and the shortcut", async () => {
    const harness = createHarness();
    harness.state.allLogin.push({ ...harness.state.allLogin[0], itemID: "item-aardvark", title: "Aardvark", username: "first" });
    await harness.pair();
    await harness.storage.recordUse("vault-personal/item-example", 5);
    expect((await harness.controller.matchLogins(1)).allLogin.map((login) => login.itemID)).toEqual(["item-example", "item-aardvark"]);
    expect((await harness.controller.matchLoginsForUrl("https://example.com/")).map((login) => login.itemID)).toEqual(["item-example", "item-aardvark"]);
    await harness.controller.fillFirstLogin(1);
    const fillMessage = harness.allFrameMessage.find((entry) => entry.message.type === "content.fillLogin")?.message;
    expect(fillMessage).toMatchObject({ username: "alex@example.com" });
  });

  it("reports no-match for the keyboard shortcut when nothing matches", async () => {
    const harness = createHarness({ tabUrl: "https://example.net/" });
    await harness.pair();
    await expectHisarError(harness.controller.fillFirstLogin(1), "no-match");
  });

  it("fills a generated password into the focused field of an allowed frame", async () => {
    const harness = createHarness({
      allFrame: [top, sameOriginFrame],
      allProbe: { 0: emptyProbe, 4: { ...emptyProbe, hasFocusedField: true } },
    });
    await harness.pair();
    await harness.controller.fillPassword(1, "generated");
    expect(harness.allFrameMessage.find((entry) => entry.message.type === "content.fillPassword")).toEqual({
      frameId: 4,
      message: { type: "content.fillPassword", expectedOrigin: "https://example.com", password: "generated" },
    });
  });

  it("asks to focus a field when none has the focus", async () => {
    const harness = createHarness();
    await harness.pair();
    await expectHisarError(harness.controller.fillPassword(1, "generated"), "not-found");
  });
});

describe("addresses", () => {
  const top = { frameId: 0, url: "https://shop.example.com/checkout", origin: "https://shop.example.com", allAncestorOrigin: [] };
  const sameOriginFrame = { frameId: 4, url: "https://shop.example.com/address", origin: "https://shop.example.com", allAncestorOrigin: ["https://shop.example.com"] };
  const crossOriginFrame = { frameId: 7, url: "https://pay.example.net/address", origin: "https://pay.example.net", allAncestorOrigin: ["https://shop.example.com"] };

  it("lists addresses and fills the frame with the focused address field", async () => {
    const harness = createHarness({
      tabUrl: top.url,
      allFrame: [top, sameOriginFrame, crossOriginFrame],
      allProbe: { 0: { ...emptyProbe, hasAddressForm: true }, 4: { ...emptyProbe, hasAddressForm: true, hasFocusedAddressField: true }, 7: { ...emptyProbe, hasAddressForm: true, hasFocusedAddressField: true } },
    });
    await harness.pair();
    expect((await harness.controller.listAddresses()).map((address) => address.title)).toEqual(["Home"]);
    expect(await harness.controller.fillAddress(1, "vault-personal", "item-home")).toBe(true);
    expect(harness.allFrameMessage.filter((entry) => entry.message.type === "content.fillAddress")).toEqual([
      {
        frameId: 4,
        message: {
          type: "content.fillAddress",
          expectedOrigin: "https://shop.example.com",
          address: { street: "1 Main St\nApt 4", city: "Springfield", region: "IL", postalCode: "62704", country: "US" },
        },
      },
    ]);
    expect(harness.allFrameMessage.some((entry) => entry.frameId === 7 && entry.message.type !== "content.probe")).toBe(false);
  });

  it("does not ask Hisar for the address when the page has no address form", async () => {
    const harness = createHarness({ allProbe: { 0: { ...emptyProbe, hasLoginForm: true } } });
    await harness.pair();
    await expectHisarError(harness.controller.fillAddress(1, "vault-personal", "item-home"), "not-found");
    expect(harness.getRequestTypes()).not.toContain("addresses.fill");
  });

  it("offers no addresses with an app that does not fill them", async () => {
    const harness = createHarness({ state: { features: [] }, allProbe: { 0: { ...emptyProbe, hasAddressForm: true } } });
    await harness.pair();
    expect((await harness.controller.getPopupState()).isAddressFillAvailable).toBe(false);
    await expectHisarError(harness.controller.listAddresses(), "invalid-request");
    await expectHisarError(harness.controller.fillAddress(1, "vault-personal", "item-home"), "invalid-request");
    expect(harness.getRequestTypes().filter((type) => String(type).startsWith("addresses."))).toEqual([]);
  });
});

describe("toolbar badge and recently used logins", () => {
  it("counts the tab's logins only over a connection that is already open", async () => {
    const harness = createHarness();
    expect(await harness.controller.getBadgeText(1)).toBe("");
    expect(harness.allRequest).toEqual([]);
    await harness.pair();
    expect(await harness.controller.getBadgeText(1)).toBe("1");
    harness.state.state = "locked";
    expect(await harness.controller.getBadgeText(1)).toBe("");
  });

  it("remembers when a login was filled", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.fillLogin(1, "vault-personal", "item-example");
    expect(await harness.controller.getAllLastUsed()).toEqual({ "vault-personal/item-example": 1_000_000 });
  });
});

describe("identities", () => {
  it("lists identities by name and email and fills the form with the focused field", async () => {
    const harness = createHarness({ allProbe: { 0: { ...emptyProbe, hasIdentityForm: true, hasFocusedIdentityField: true } } });
    await harness.pair();
    expect(await harness.controller.listIdentities()).toEqual([{ vaultID: "vault-personal", vaultName: "Personal", itemID: "item-alex", title: "Alex", summary: "Alex Example · alex@example.com" }]);
    expect(await harness.controller.fillIdentity(1, "vault-personal", "item-alex")).toBe(true);
    const fill = harness.allFrameMessage.find((entry) => entry.message.type === "content.fillIdentity");
    expect(fill?.message).toMatchObject({ type: "content.fillIdentity", expectedOrigin: "https://example.com", identity: { firstName: "Alex", phone: "+1 555 0100", address: { city: "Springfield" } } });
  });

  it("does not ask for the identity on a page without a form for it", async () => {
    const harness = createHarness();
    await harness.pair();
    await expectHisarError(harness.controller.fillIdentity(1, "vault-personal", "item-alex"), "not-found");
    expect(harness.state.allIdentityRequest ?? []).toEqual([]);
  });
});

describe("cards", () => {
  const top = { frameId: 0, url: "https://shop.example.com/checkout", origin: "https://shop.example.com", allAncestorOrigin: [] };
  const paymentFrame = { frameId: 7, url: "https://pay.example.net/card", origin: "https://pay.example.net", allAncestorOrigin: ["https://shop.example.com"] };

  it("lists cards without their numbers and fills the page's own payment form, never a cross-origin frame", async () => {
    const harness = createHarness({
      tabUrl: top.url,
      allFrame: [top, paymentFrame],
      allProbe: { 0: { ...emptyProbe, hasCardForm: true }, 7: { ...emptyProbe, hasCardForm: true, hasFocusedCardField: true } },
    });
    await harness.pair();
    const allCard = await harness.controller.listCards();
    expect(allCard).toEqual([{ vaultID: "vault-personal", vaultName: "Personal", itemID: "item-visa", title: "Visa", brand: "Visa", last4: "1111", expiry: "12/30" }]);
    expect(await harness.controller.fillCard(1, "vault-personal", "item-visa")).toBe(true);
    const allFill = harness.allFrameMessage.filter((entry) => entry.message.type === "content.fillCard");
    expect(allFill).toEqual([
      {
        frameId: 0,
        message: {
          type: "content.fillCard",
          expectedOrigin: "https://shop.example.com",
          card: { cardholder: "Alex Example", number: "4111111111111111", expiryMonth: "12", expiryYear: "2030", securityCode: "123", brand: "Visa" },
        },
      },
    ]);
    expect(harness.allFrameMessage.some((entry) => entry.frameId === 7)).toBe(false);
  });

  it("does not ask for the card when the page has no payment form", async () => {
    const harness = createHarness({ allProbe: { 0: { ...emptyProbe, hasLoginForm: true } } });
    await harness.pair();
    await expectHisarError(harness.controller.fillCard(1, "vault-personal", "item-visa"), "not-found");
    expect(harness.state.allCardRequest ?? []).toEqual([]);
  });

  it("refuses cards with an app that does not fill them", async () => {
    const harness = createHarness({ state: { features: ["addresses"] } });
    await harness.pair();
    await expectHisarError(harness.controller.listCards(), "invalid-request");
    expect(harness.getRequestTypes().filter((type) => String(type).startsWith("cards."))).toEqual([]);
  });
});

describe("unlocking with the master password", () => {
  it("unlocks with the right password and says when it is wrong", async () => {
    const harness = createHarness({ state: { state: "locked" } });
    await harness.pair();
    expect(await harness.controller.getPopupState()).toMatchObject({ view: "locked", isPasswordUnlockAvailable: true });
    await expectHisarError(harness.controller.unlockWithPassword("guess"), "wrong-password");
    await expectHisarError(harness.controller.unlockWithPassword(""), "invalid-request");
    await harness.controller.unlockWithPassword("master password");
    expect((await harness.controller.getPopupState()).view).toBe("unlocked");
  });

  it("does not send the password to an app that cannot take it", async () => {
    const harness = createHarness({ state: { state: "locked", features: ["addresses"] } });
    await harness.pair();
    expect(await harness.controller.getPopupState()).toMatchObject({ view: "locked", isPasswordUnlockAvailable: false });
    await expectHisarError(harness.controller.unlockWithPassword("master password"), "invalid-request");
    expect(harness.allRequest.some((request) => request.type === "unlock.password")).toBe(false);
  });
});

describe("vault", () => {
  it("lists every vault's items, shows one without its secrets and reveals a field when asked", async () => {
    const harness = createHarness();
    await harness.pair();
    expect((await harness.controller.listItems({})).map((item) => item.title)).toEqual(["Example", "Visa", "Wi-Fi"]);
    expect((await harness.controller.listItems({ query: "vis" })).map((item) => item.itemID)).toEqual(["item-visa"]);
    expect((await harness.controller.listItems({ category: "secure-note" })).map((item) => item.itemID)).toEqual(["item-wifi"]);
    const visa = await harness.controller.getItem("vault-personal", "item-visa");
    expect(visa.fields.find((field) => field.label === "Card number")).toEqual({ id: "field:1", label: "Card number", kind: "secret" });
    expect(await harness.controller.revealItemField("vault-personal", "item-visa", "field:1")).toBe("4111 1111 1111 1111");
    expect(harness.state.allRevealRequest).toEqual(["item-visa/field:1"]);
    await harness.controller.setItemFavorite("vault-personal", "item-wifi", true);
    expect((await harness.controller.listItems({ isFavoriteOnly: true })).map((item) => [item.itemID, item.isFavorite])).toEqual([["item-wifi", true]]);
    expect(await harness.controller.getItemIcon("https://example.com")).toBe("");
    expect(await harness.controller.getItemIcon("chrome://settings")).toBe("");
  });

  it("refuses the vault with an app that does not announce it, without asking", async () => {
    const harness = createHarness({ state: { features: ["addresses"] } });
    await harness.pair();
    await expectHisarError(harness.controller.listItems({}), "invalid-request");
    await expectHisarError(harness.controller.revealItemField("vault-personal", "item-visa", "field:1"), "invalid-request");
    expect(harness.getRequestTypes().filter((type) => String(type).startsWith("items."))).toEqual([]);
  });
});

describe("save offers", () => {
  it("keeps the offer entirely in the popup without sending a page message", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new-user", "pw");
    expect(offer).toEqual({
      offerID: expect.any(String),
      kind: "save",
      host: "example.com",
      username: "new-user",
      title: undefined,
      defaultTitle: "example.com",
      allVault: [
        { vaultID: "vault-personal", name: "Personal", isPersonal: true },
        { vaultID: "vault-family", name: "Family", isPersonal: false },
      ],
    });
    expect(harness.allFrameMessage).toEqual([]);
    expect(await harness.controller.getPendingSaveOffer(1)).toEqual(offer);
  });

  it("saves a new login with the title, username and vault chosen in the popup", async () => {
    const harness = createHarness({ tabUrl: "https://www.shop.example/login" });
    await harness.pair();
    const offer = await harness.controller.handleLoginSubmitted(1, "https://www.shop.example/login", "new-user", "pw");
    expect(offer?.defaultTitle).toBe("shop.example");
    await harness.controller.actOnSaveOffer(1, offer!.offerID, "save", { title: " Shop ", username: "alex", vaultID: "vault-family" });
    expect(harness.state.allLogin.at(-1)).toMatchObject({ vaultID: "vault-family", title: "Shop", username: "alex", password: "pw" });
  });

  it("ignores a vault the offer did not list, and asks no vault of an app without save options", async () => {
    const harness = createHarness({ tabUrl: "https://shop.example/login" });
    await harness.pair();
    const offer = await harness.controller.handleLoginSubmitted(1, "https://shop.example/login", "new-user", "pw");
    await harness.controller.actOnSaveOffer(1, offer!.offerID, "save", { title: "Shop", username: "new-user", vaultID: "vault-elsewhere" });
    expect(harness.state.allLogin.at(-1)).toMatchObject({ vaultID: "vault-personal", title: "Shop" });

    const older = createHarness({ state: { features: ["addresses"] } });
    await older.pair();
    const olderOffer = await older.controller.handleLoginSubmitted(1, "https://shop.example/login", "new-user", "pw");
    expect(olderOffer?.allVault).toBeUndefined();
    expect(older.getRequestTypes()).not.toContain("vaults.list");
  });

  it("offers to update a changed password", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "alex@example.com", "new password");
    expect(offer).toMatchObject({ kind: "update", title: "Example" });
  });

  it("offers nothing for an unchanged login", async () => {
    const harness = createHarness();
    await harness.pair();
    expect(await harness.controller.handleLoginSubmitted(1, "https://example.com/", "alex@example.com", "correct horse battery staple")).toBeUndefined();
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("offers nothing and does not ask the desktop on a never-listed site", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.storage.addNeverOrigin("https://example.com");
    expect(await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "a", "b")).toBeUndefined();
    expect(harness.getRequestTypes()).not.toContain("logins.prepare");
  });

  it("offers nothing while not paired, locked, or on non-web pages", async () => {
    const notPaired = createHarness();
    expect(await notPaired.controller.handleLoginSubmitted(1, "https://example.com/", "a", "b")).toBeUndefined();
    const locked = createHarness();
    await locked.pair();
    locked.state.state = "locked";
    expect(await locked.controller.handleLoginSubmitted(1, "https://example.com/", "a", "b")).toBeUndefined();
    const unlocked = createHarness();
    await unlocked.pair();
    expect(await unlocked.controller.handleLoginSubmitted(1, "file:///tmp/login.html", "a", "b")).toBeUndefined();
  });

  it("uses the username from the first step of a two-step sign-in", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleUsernameSubmitted(1, "https://example.com/identifier", "alex@example.com");
    const offer = await harness.controller.handleLoginSubmitted(1, "https://example.com/password", "", "rotated");
    expect(offer).toMatchObject({ kind: "update", username: "alex@example.com" });
    expect(harness.allRequest.find((request) => request.type === "logins.prepare")).toMatchObject({ username: "alex@example.com" });
  });

  it("does not use a username remembered on another site or after it expired", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleUsernameSubmitted(1, "https://other.example.net/", "someone");
    expect(await harness.controller.handleLoginSubmitted(1, "https://example.com/", "", "pw")).toMatchObject({ username: "" });
    await harness.controller.handleUsernameSubmitted(2, "https://example.com/", "alex@example.com");
    harness.advanceTime(11 * 60 * 1000);
    expect(await harness.controller.handleLoginSubmitted(2, "https://example.com/", "", "pw")).toMatchObject({ username: "" });
  });

  it("saves a new login in the desktop", async () => {
    const harness = createHarness({ tabUrl: "https://shop.example.com/login" });
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://shop.example.com/login", "buyer", "pw"))!;
    await harness.controller.actOnSaveOffer(1, offer.offerID, "save");
    const saved = harness.state.allLogin.find((login) => login.username === "buyer");
    expect(saved).toMatchObject({ title: "shop.example.com", password: "pw" });
    expect(harness.allRequest.find((request) => request.type === "logins.save")).not.toHaveProperty("itemID");
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("updates the matching item for a changed password", async () => {
    const harness = createHarness({ tabUrl: "https://example.com/" });
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "alex@example.com", "rotated"))!;
    await harness.controller.actOnSaveOffer(1, offer.offerID, "save");
    expect(harness.allRequest.find((request) => request.type === "logins.save")).toMatchObject({ vaultID: "vault-personal", itemID: "item-example" });
    expect(harness.state.allLogin[0].password).toBe("rotated");
    expect(harness.state.allLogin).toHaveLength(1);
  });

  it("expires a claimed offer on save failure so retry requires a fresh submission", async () => {
    const harness = createHarness({ tabUrl: "https://example.com/" });
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "new", "pw"))!;
    harness.state.isOffline = true;
    await expectHisarError(harness.controller.actOnSaveOffer(1, offer.offerID, "save"), "offline");
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("remembers Never for this site per origin", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/a", "new", "pw"))!;
    await harness.controller.actOnSaveOffer(1, offer.offerID, "never");
    expect(harness.area.data.allNeverOrigin).toEqual(["https://example.com"]);
    expect(await harness.controller.handleLoginSubmitted(1, "https://example.com/b", "new", "pw")).toBeUndefined();
    expect(await harness.controller.handleLoginSubmitted(1, "https://www.example.com/", "new", "pw")).toBeDefined();
  });

  it("drops the offer on Not now", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "new", "pw"))!;
    await harness.controller.actOnSaveOffer(1, offer.offerID, "not-now");
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
    expect(harness.getRequestTypes()).not.toContain("logins.save");
  });

  it("expires offers after two minutes and forgets them when the tab closes", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "new", "pw"))!;
    harness.advanceTime(121_000);
    await expectHisarError(harness.controller.actOnSaveOffer(1, offer.offerID, "save"), "not-found");
    await harness.controller.handleLoginSubmitted(2, "https://example.com/", "new", "pw");
    harness.controller.handleTabRemoved(2);
    expect(await harness.controller.getPendingSaveOffer(2)).toBeNull();
  });

  it("refuses an offer ID from another tab", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "new", "pw"))!;
    await expectHisarError(harness.controller.actOnSaveOffer(2, offer.offerID, "save"), "not-found");
  });

  it("drops an offer when the browser is paired again, as after another account signs in", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "first-account", "first password"))!;
    harness.state.allPairing = [];
    await harness.pair();
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
    await expectHisarError(harness.controller.actOnSaveOffer(1, offer.offerID, "save"), "not-found");
    expect(harness.getRequestTypes()).not.toContain("logins.save");
  });

  it("forgets a remembered username when the browser is paired again", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleUsernameSubmitted(1, "https://example.com/identifier", "alex@example.com");
    harness.state.allPairing = [];
    await harness.pair();
    expect(await harness.controller.handleLoginSubmitted(1, "https://example.com/password", "", "rotated")).toMatchObject({ kind: "save", username: "" });
    expect(harness.allRequest.filter((request) => request.type === "logins.prepare").at(-1)).toMatchObject({ username: "" });
  });

  it("never sends an offer's password under a pairing made while it is being saved", async () => {
    const harness = createHarness({ tabUrl: "https://example.com/" });
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/", "first-account", "first password"))!;
    const firstToken = await harness.storage.getToken();
    const release = holdNextTokenRead(harness.storage);
    const saving = harness.controller.actOnSaveOffer(1, offer.offerID, "save");
    harness.state.allPairing = [];
    await harness.pair();
    const secondToken = await harness.storage.getToken();
    release(firstToken);
    await expectHisarError(saving, "not-paired");
    expect(harness.getRequestTypes()).not.toContain("logins.save");
    expect(await harness.storage.getToken()).toBe(secondToken);
  });

  it("never checks a remembered username under a pairing made while the password is checked", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleUsernameSubmitted(1, "https://example.com/identifier", "alex@example.com");
    const firstToken = await harness.storage.getToken();
    const release = holdNextTokenRead(harness.storage);
    const checking = harness.controller.handleLoginSubmitted(1, "https://example.com/password", "", "second password");
    await Promise.resolve();
    harness.state.allPairing = [];
    await harness.pair();
    const secondToken = await harness.storage.getToken();
    release(firstToken);
    expect(await checking).toBeUndefined();
    expect(harness.allRequest.filter((request) => request.type === "logins.prepare")).toEqual([]);
    expect(await harness.storage.getToken()).toBe(secondToken);
  });

  it("invalidates a changed offer when a later submission is unchanged", async () => {
    const harness = createHarness();
    await harness.pair();
    const first = (await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "alex@example.com", "changed"))!;
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "alex@example.com", "correct horse battery staple");
    await expectHisarError(harness.controller.actOnSaveOffer(1, first.offerID, "save"), "not-found");
    expect(harness.getRequestTypes()).not.toContain("logins.save");
  });

  it("leaves Hisar room for other tabs' offers however often one page submits", async () => {
    const harness = createHarness({ tabUrl: "https://example.com/login" });
    await harness.pair();
    let latest;
    for (let submission = 0; submission < 200; submission++) {
      latest = await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", `page password ${submission}`);
    }
    expect(await harness.controller.handleLoginSubmitted(2, "https://example.com/login", "other", "other tab's password")).toMatchObject({ kind: "save" });
    await harness.controller.actOnSaveOffer(1, latest!.offerID, "save");
    expect(harness.state.allLogin.find((login) => login.username === "new")).toMatchObject({ password: "page password 199" });
  });

  it("allows only the immediate same-origin submit navigation and rejects subsequent navigation", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw");
    harness.controller.handleTabNavigation(1, "https://example.com/welcome");
    expect(await harness.controller.getPendingSaveOffer(1)).not.toBeNull();
    harness.controller.handleTabNavigation(1, "https://example.com/another");
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("forgets pending credentials after observing a lock, even if the app unlocks again", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw");
    harness.state.state = "locked";
    expect((await harness.controller.getPopupState()).view).toBe("locked");
    harness.state.state = "unlocked";
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("keeps the pending badge through a frame navigation and the immediate submit navigation", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw");
    expect(harness.allSaveBadge.get(1)).toBe(true);
    harness.controller.handleTabNavigation(1, "https://ads.example.net/frame", 7);
    expect(harness.allSaveBadge.get(1)).toBe(true);
    harness.controller.handleTabNavigation(1, "https://example.com/welcome");
    expect(harness.allSaveBadge.get(1)).toBe(true);
    harness.controller.handleTabNavigation(1, "https://example.com/another");
    expect(harness.allSaveBadge.get(1)).toBe(false);
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("keeps the offer while the app cannot be reached and saves it once the app answers again", async () => {
    const harness = createHarness({ tabUrl: "https://example.com/login" });
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw"))!;
    harness.state.isDesktopUnavailable = true;
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
    expect(harness.allSaveBadge.get(1)).toBe(true);
    harness.state.isDesktopUnavailable = false;
    expect(await harness.controller.getPendingSaveOffer(1)).toEqual(offer);
    await harness.controller.actOnSaveOffer(1, offer.offerID, "save");
    expect(harness.state.allLogin.find((login) => login.username === "new")).toMatchObject({ password: "pw" });
  });

  it("keeps an unreachable app's offer only until its capture deadline", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw");
    harness.state.isDesktopUnavailable = true;
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
    harness.advanceTime(120_000);
    expect(harness.allSaveBadge.get(1)).toBe(false);
    harness.state.isDesktopUnavailable = false;
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("drops the offer when the app refuses its review, as after another account signs in", async () => {
    const harness = createHarness();
    await harness.pair();
    await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw");
    const email = harness.state.email;
    harness.state.email = "other@example.com";
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
    expect(harness.allSaveBadge.get(1)).toBe(false);
    harness.state.email = email;
    expect(await harness.controller.getPendingSaveOffer(1)).toBeNull();
  });

  it("rejects a late submission from a document that has already navigated away", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw", 0, "https://example.com/login", "old-document");
    expect(offer).toBeUndefined();
    expect(harness.getRequestTypes()).not.toContain("logins.prepare");
  });

  it("binds the immediate submit navigation while a document lookup is pending", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.bridge.getFrameDocumentID = async () => {
      harness.controller.handleTabNavigation(1, "https://example.com/welcome", 0, "new-document");
      return "new-document";
    };
    const offer = await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw", 0, "https://example.com/login", "old-document");
    expect(offer).toMatchObject({ kind: "save" });
    expect(await harness.controller.getPendingSaveOffer(1)).toEqual(offer);
  });

  it("does not dispatch a save after navigation while the final token read is pending", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw"))!;
    const token = await harness.storage.getToken();
    const original = harness.storage.getToken.bind(harness.storage);
    const arrived = Promise.withResolvers<void>();
    const pending = Promise.withResolvers<string | undefined>();
    let reads = 0;
    harness.storage.getToken = async () => {
      if (++reads === 2) {
        arrived.resolve();
        return pending.promise;
      }
      return original();
    };
    const saving = harness.controller.actOnSaveOffer(1, offer.offerID, "save");
    await arrived.promise;
    harness.controller.handleTabNavigation(1, "https://other.example/login");
    pending.resolve(token);
    await expectHisarError(saving, "not-found");
    expect(harness.getRequestTypes()).not.toContain("logins.save");
  });

  it("claims only one write when the popup submits twice", async () => {
    const harness = createHarness();
    await harness.pair();
    const offer = (await harness.controller.handleLoginSubmitted(1, "https://example.com/login", "new", "pw"))!;
    const results = await Promise.allSettled([harness.controller.actOnSaveOffer(1, offer.offerID, "save"), harness.controller.actOnSaveOffer(1, offer.offerID, "save")]);
    expect(results.filter(result => result.status === "fulfilled")).toHaveLength(1);
    expect(harness.getRequestTypes().filter(type => type === "logins.save")).toHaveLength(1);
  });
});

describe("update required", () => {
  const appRequirement = { target: "app" as const, currentVersion: "0.1.5", minimumVersion: "0.1.6", updateURL: "https://tryhisar.com/download" };
  const extensionRequirement = {
    target: "extension" as const,
    currentVersion: "0.1.0",
    minimumVersion: "0.3.0",
    updateURL: "https://chromewebstore.google.com/detail/mmipiffoogblblocokimpemdopmdjghf",
  };

  it("shows the update view when the Mac app is too old and the desktop refuses fills", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.updateRequired = appRequirement;
    expect(await harness.controller.getPopupState(true)).toEqual({ view: "update-required", updateRequired: appRequirement });
    await expectHisarError(harness.controller.fillLogin(1, "vault-personal", "item-example"), "update-required");
    expect(harness.allFrameMessage.some((entry) => entry.message.type === "content.fillLogin")).toBe(false);
  });

  it("maps an update-required answer to the status request to the update view", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.updateRequired = appRequirement;
    const popupState = await harness.controller.getPopupState();
    expect(popupState.view).toBe("update-required");
    expect(popupState.errorMessage).toBe("Hisar needs an update: the server requires version 0.1.6 or later. Open Hisar to update.");
  });

  it("refuses matches and fills without asking the desktop while the extension is too old", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.updateRequired = extensionRequirement;
    expect(await harness.controller.getPopupState(true)).toEqual({ view: "update-required", updateRequired: extensionRequirement });
    const requestCount = harness.allRequest.length;
    await expectHisarError(harness.controller.matchLogins(1), "update-required");
    await expectHisarError(harness.controller.fillFirstLogin(1), "update-required");
    await expectHisarError(harness.controller.getPasswordForTab(1, "vault-personal", "item-example"), "update-required");
    expect(harness.allRequest.length).toBe(requestCount);
    const error = await harness.controller.matchLogins(1).catch((caught: Error) => caught);
    expect((error as Error).message).toBe("Update the Hisar extension: this server requires version 0.3.0 or later.");
  });

  it("fills again once a newer hello no longer asks for an update", async () => {
    const harness = createHarness();
    await harness.pair();
    harness.state.updateRequired = extensionRequirement;
    await harness.controller.getPopupState(true);
    harness.state.updateRequired = null;
    expect((await harness.controller.getPopupState(true)).view).toBe("unlocked");
    expect((await harness.controller.matchLogins(1)).allLogin).toHaveLength(1);
  });
});
