import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { allTestVault, createApiMock, createItem, createStatus } from "../testing";
import type { PasswordHealth } from "../api";

const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof createApiMock> }));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return {
    api: apiMock.current,
    getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
    createEmptyItem: () => ({ id: "", revision: "", category: "", title: "", username: "", urls: [], password: "", notes: "", fields: [], publicKey: "", fingerprint: "", keyType: "" }),
  };
});

vi.mock("@wailsio/runtime", () => ({ Events: { On: () => () => undefined } }));

const { store } = await import("../store");
const { forgetPasswordHealth, passwordHealth } = await import("../passwordHealth");
const MainView = (await import("./MainView.vue")).default;
const SecuritySection = (await import("./SecuritySection.vue")).default;
const api = apiMock.current;

const routerItem = createItem({ id: "router", title: "Router admin" });

function createReport(overrides: Partial<PasswordHealth> = {}): PasswordHealth {
  return {
    items: [
      {
        vaultId: "personal",
        vaultName: "Personal",
        itemId: "router",
        title: "Router admin",
        category: "login",
        findings: [
          {
            kind: "reused",
            message: "This password is also used by 1 other item.",
            sharedWith: [{ vaultId: "family", vaultName: "Family", itemId: "nas", title: "NAS" }],
          },
          { kind: "weak", message: "This password is easy to guess.", sharedWith: [] },
        ],
      },
    ],
    summary: { breached: 0, reused: 1, weak: 1, expired: 0, expiring: 0 },
    itemCount: 4,
    passwordCount: 3,
    breachCheck: "off",
    unreadableItemCount: 0,
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  forgetPasswordHealth();
  Object.assign(store, {
    status: createStatus("unlocked"),
    allVault: allTestVault,
    selectedVaultID: "personal",
    listVaultID: "personal",
    allItem: [routerItem],
    selectedItem: null,
    editorMode: "view",
    searchQuery: "",
    errorMessage: "",
    isSettingsOpen: false,
    isShareLinksOpen: false,
  });
});

describe("password health", () => {
  it("lists findings from the sidebar and says the breach check is off", async () => {
    api.getPasswordHealth.mockResolvedValue(createReport());
    const wrapper = mount(MainView, { attachTo: document.body });
    await wrapper.find('[data-testid="open-password-health"]').trigger("click");
    await flushPromises();
    const panel = wrapper.find('[data-testid="password-health-panel"]');
    expect(panel.exists()).toBe(true);
    expect(panel.find('[data-testid="password-health-item-router"]').text()).toContain("Router admin");
    expect(panel.text()).toContain("This password is easy to guess.");
    expect(panel.text()).toContain("NAS");
    expect(panel.find('[data-testid="password-health-breach-off"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it("opens a reported item and closes the panel", async () => {
    api.getPasswordHealth.mockResolvedValue(createReport());
    api.listAllItem.mockResolvedValue([routerItem]);
    api.getItem.mockResolvedValue(routerItem);
    const wrapper = mount(MainView, { attachTo: document.body });
    await wrapper.find('[data-testid="open-password-health"]').trigger("click");
    await flushPromises();
    await wrapper.find('[data-testid="password-health-item-router"] .item-button').trigger("click");
    await flushPromises();
    expect(api.getItem).toHaveBeenCalledWith("personal", "router");
    expect(passwordHealth.isOpen).toBe(false);
    expect(store.selectedItem?.id).toBe("router");
    wrapper.unmount();
  });

  it("shows no problems and a failed breach check", async () => {
    api.getPasswordHealth.mockResolvedValue(
      createReport({ items: [], summary: { breached: 0, reused: 0, weak: 0, expired: 0, expiring: 0 }, breachCheck: "failed", breachCheckError: "Hisar couldn't reach haveibeenpwned.com." }),
    );
    const wrapper = mount(MainView, { attachTo: document.body });
    await wrapper.find('[data-testid="open-password-health"]').trigger("click");
    await flushPromises();
    expect(wrapper.find('[data-testid="password-health-empty"]').text()).toContain("4 items");
    expect(wrapper.find('[data-testid="password-health-breach-failed"]').text()).toContain("haveibeenpwned.com");
    wrapper.unmount();
  });

  it("forgets the report when Hisar locks", async () => {
    api.getPasswordHealth.mockResolvedValue(createReport());
    const wrapper = mount(MainView, { attachTo: document.body });
    await wrapper.find('[data-testid="open-password-health"]').trigger("click");
    await flushPromises();
    forgetPasswordHealth();
    await flushPromises();
    expect(passwordHealth.report).toBeNull();
    expect(wrapper.find('[data-testid="password-health-panel"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("turns the breach check on in Settings, off by default", async () => {
    const wrapper = mount(SecuritySection);
    await flushPromises();
    const toggle = wrapper.find<HTMLInputElement>('[data-testid="breach-check-switch"]');
    expect(toggle.element.checked).toBe(false);
    expect(wrapper.text()).toContain("only the first 5 characters");
    await toggle.setValue(true);
    await flushPromises();
    expect(api.setBreachCheckEnabled).toHaveBeenCalledWith(true);
    expect(passwordHealth.isBreachCheckEnabled).toBe(true);
    wrapper.unmount();
  });
});
