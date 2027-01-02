import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createApiMock, createStatus } from "../testing";

const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof createApiMock> }));
const runtime = vi.hoisted(() => ({ listenerByName: new Map<string, () => void>() }));

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (name: string, listener: () => void) => {
      runtime.listenerByName.set(name, listener);
      return () => runtime.listenerByName.delete(name);
    },
  },
}));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return {
    api: apiMock.current,
    // As api.ts writes errors: a sentence with a capital and a full stop.
    getErrorMessage: (error: unknown) => {
      const message = error instanceof Error ? error.message : String(error);
      const sentence = message[0].toUpperCase() + message.slice(1);
      return /[.?!]$/.test(sentence) ? sentence : `${sentence}.`;
    },
  };
});

const { store } = await import("../store");
const UnlockView = (await import("./UnlockView.vue")).default;
const SecurityKeysSetting = (await import("./SecurityKeysSetting.vue")).default;
const api = apiMock.current;

function createPendingPromise<Value>() {
  let resolvePromise: (value: Value) => void = () => undefined;
  let rejectPromise: (error: Error) => void = () => undefined;
  const promise = new Promise<Value>((resolve, reject) => {
    resolvePromise = resolve;
    rejectPromise = reject;
  });
  return { promise, resolvePromise, rejectPromise };
}

function createLockedStatus(securityKeyReady: boolean) {
  return { ...createStatus("locked"), securityKeyAvailable: true, securityKeyCount: securityKeyReady ? 1 : 0, securityKeyReady };
}

beforeEach(() => {
  vi.clearAllMocks();
  runtime.listenerByName.clear();
  Object.assign(store, { status: createLockedStatus(false), errorMessage: "", isBusy: false, allVault: [] });
});

describe("UnlockView with a security key", () => {
  it("offers no security key when none is added", () => {
    const wrapper = mount(UnlockView);
    expect(wrapper.find('[data-testid="use-security-key"]').exists()).toBe(false);
    expect(api.unlockWithSecurityKey).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it("asks the key by itself, says when to touch it, and stays quiet without a key", async () => {
    store.status = createLockedStatus(true);
    const pending = createPendingPromise<ReturnType<typeof createStatus>>();
    api.unlockWithSecurityKey.mockReturnValue(pending.promise);
    api.getStatus.mockResolvedValue(createLockedStatus(true));
    const wrapper = mount(UnlockView, { attachTo: document.body });
    await flushPromises();
    expect(api.unlockWithSecurityKey).toHaveBeenCalledWith("");
    expect(wrapper.get('[data-testid="security-key-waiting"]').text()).toContain("Hisar is looking for it");
    runtime.listenerByName.get("security-key-touch")?.();
    await flushPromises();
    expect(wrapper.get('[data-testid="security-key-waiting"]').text()).toContain("Touch your security key.");
    expect(document.activeElement).toBe(wrapper.get('input[name="password"]').element);

    pending.rejectPromise(new Error("connect your security key and try again"));
    await flushPromises();
    expect(store.errorMessage).toBe("");
    expect(wrapper.find('[data-testid="use-security-key"]').exists()).toBe(true);

    // Asked with the button, a missing key is an error.
    api.unlockWithSecurityKey.mockRejectedValue(new Error("connect your security key and try again"));
    await wrapper.get('[data-testid="use-security-key"]').trigger("click");
    await flushPromises();
    expect(store.errorMessage).toBe("Connect your security key and try again.");
    wrapper.unmount();
  });

  it("asks for the key's PIN and unlocks with it", async () => {
    store.status = createLockedStatus(true);
    api.unlockWithSecurityKey.mockRejectedValueOnce(new Error("enter your security key's PIN"));
    const wrapper = mount(UnlockView, { attachTo: document.body });
    await flushPromises();
    const pinInput = wrapper.get('[data-testid="security-key-pin-form"] input[name="securityKeyPIN"]');
    expect(document.activeElement).toBe(pinInput.element);
    expect(store.errorMessage).toBe("");

    api.unlockWithSecurityKey.mockResolvedValueOnce(createStatus("unlocked"));
    api.getStatus.mockResolvedValue(createStatus("unlocked"));
    api.listAllVault.mockResolvedValue([]);
    await pinInput.setValue("123456");
    await wrapper.get('[data-testid="security-key-pin-form"]').trigger("submit");
    await flushPromises();
    expect(api.unlockWithSecurityKey).toHaveBeenLastCalledWith("123456");
    expect(store.status.state).toBe("unlocked");
    wrapper.unmount();
  });

  it("cancels the key when the master password unlocks", async () => {
    store.status = createLockedStatus(true);
    api.unlockWithSecurityKey.mockReturnValue(new Promise(() => undefined));
    api.unlock.mockResolvedValue(createStatus("locked"));
    const wrapper = mount(UnlockView, { attachTo: document.body });
    await flushPromises();
    await wrapper.get('input[name="password"]').setValue("correct horse");
    await wrapper.get("form.unlock-form").trigger("submit");
    await flushPromises();
    expect(api.cancelSecurityKey).toHaveBeenCalled();
    expect(api.unlock).toHaveBeenCalledWith("correct horse");
    wrapper.unmount();
  });
});

describe("Settings → Security keys", () => {
  beforeEach(() => {
    store.status = { ...createStatus("unlocked"), securityKeyAvailable: true, securityKeyCount: 1, securityKeyReady: false };
  });

  it("lists the keys and removes one after confirming", async () => {
    api.listSecurityKeys.mockResolvedValue([{ id: "k1", name: "YubiKey", isUserVerified: true, addedAt: "2026-11-02T09:30:00Z" }]);
    api.removeSecurityKey.mockResolvedValue({ ...createStatus("unlocked"), securityKeyAvailable: true, securityKeyCount: 0, securityKeyReady: false });
    const wrapper = mount(SecurityKeysSetting);
    await flushPromises();
    const row = wrapper.get('[data-testid="security-key-row"]');
    expect(row.text()).toContain("YubiKey");
    expect(row.text()).toContain("Asks for its PIN");
    api.listSecurityKeys.mockResolvedValue([]);
    await wrapper.get('[data-testid="remove-security-key"]').trigger("click");
    expect(api.removeSecurityKey).not.toHaveBeenCalled();
    await wrapper.get('[data-testid="confirm-remove-security-key"]').trigger("click");
    await flushPromises();
    expect(api.removeSecurityKey).toHaveBeenCalledWith("k1");
    expect(wrapper.find('[data-testid="security-key-row"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("adds a key with the master password, then its PIN", async () => {
    api.listSecurityKeys.mockResolvedValue([]);
    api.getStatus.mockResolvedValue({ ...createStatus("unlocked"), securityKeyAvailable: true, securityKeyCount: 1, securityKeyReady: false });
    const wrapper = mount(SecurityKeysSetting, { attachTo: document.body });
    await flushPromises();
    await wrapper.get('[data-testid="add-security-key"]').trigger("click");
    const form = wrapper.get('[data-testid="add-security-key-form"]');
    await form.get('input[name="securityKeyName"]').setValue("Primary");
    await form.get('input[name="securityKeyPassword"]').setValue("correct horse");
    api.addSecurityKey.mockRejectedValueOnce(new Error("enter your security key's PIN"));
    await form.trigger("submit");
    await flushPromises();
    expect(api.addSecurityKey).toHaveBeenLastCalledWith("correct horse", "Primary", "");

    const pending = createPendingPromise<{ id: string; name: string; isUserVerified: boolean; addedAt: string }>();
    api.addSecurityKey.mockReturnValueOnce(pending.promise);
    await wrapper.get('input[name="securityKeyPIN"]').setValue("123456");
    await wrapper.get('[data-testid="security-key-pin-form"]').trigger("submit");
    expect(api.addSecurityKey).toHaveBeenLastCalledWith("correct horse", "Primary", "123456");
    runtime.listenerByName.get("security-key-touch")?.();
    runtime.listenerByName.get("security-key-touch")?.();
    await flushPromises();
    expect(wrapper.get('[data-testid="security-key-waiting"]').text()).toContain("once more");

    api.listSecurityKeys.mockResolvedValue([{ id: "k2", name: "Primary", isUserVerified: true, addedAt: "2027-01-02T09:30:00Z" }]);
    pending.resolvePromise({ id: "k2", name: "Primary", isUserVerified: true, addedAt: "2027-01-02T09:30:00Z" });
    await flushPromises();
    expect(wrapper.find('[data-testid="security-key-waiting"]').exists()).toBe(false);
    expect(wrapper.get('[data-testid="security-key-row"]').text()).toContain("Primary");
    wrapper.unmount();
  });

  it("shows why adding failed and keeps the form", async () => {
    api.listSecurityKeys.mockResolvedValue([]);
    const wrapper = mount(SecurityKeysSetting);
    await flushPromises();
    await wrapper.get('[data-testid="add-security-key"]').trigger("click");
    await wrapper.get('input[name="securityKeyPassword"]').setValue("wrong");
    api.addSecurityKey.mockRejectedValueOnce(new Error("The master password is incorrect."));
    await wrapper.get('[data-testid="add-security-key-form"]').trigger("submit");
    await flushPromises();
    expect(wrapper.get('[data-testid="add-security-key-error"]').text()).toBe("The master password is incorrect.");
    wrapper.unmount();
  });
});
