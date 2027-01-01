import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import type { ItemVersion, ItemVersionList } from "../api";
import { buildVersionRows, describeVersionChanges } from "../itemVersion";
import { allTestVault, createApiMock, createItem, createStatus } from "../testing";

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
const ItemDetailPanel = (await import("./ItemDetailPanel.vue")).default;
const ItemHistoryDialog = (await import("./ItemHistoryDialog.vue")).default;
const api = apiMock.current;
enableAutoUnmount(afterEach);

function createVersion(overrides: Partial<ItemVersion>): ItemVersion {
  return { revision: "", updatedAt: "2026-12-01T10:00:00Z", updatedBy: "You", title: "GitHub", isCurrent: false, isDeleted: false, isUnavailable: false, changedFields: [], ...overrides };
}

const history: ItemVersionList = {
  canRestore: true,
  versions: [
    createVersion({ revision: "rev-3", updatedAt: "2026-12-03T10:00:00Z", isCurrent: true, changedFields: ["Password"] }),
    createVersion({ revision: "rev-2", updatedAt: "2026-12-02T10:00:00Z", updatedBy: "Ada", isUnavailable: true }),
    createVersion({ revision: "rev-1" }),
  ],
};
const current = createItem({ id: "github", revision: "rev-3", password: "new-password" });
const oldVersion = createItem({ id: "github", revision: "rev-1", password: "old-password", fields: [{ name: "Recovery code", value: "old-code", concealed: true }] });

beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(store, {
    status: createStatus("unlocked"),
    allVault: allTestVault.map((vault) => ({ ...vault })),
    selectedVaultID: "personal",
    listVaultID: "personal",
    allItem: [current],
    selectedItem: current,
    allFavorite: [],
    isAllItemsSelected: false,
    editorMode: "view",
    errorMessage: "",
    noticeMessage: "",
    isBusy: false,
    itemDetailDialog: null,
  });
  api.listItemVersions.mockResolvedValue(history);
  api.getItemVersion.mockResolvedValue(oldVersion);
  api.listAllItem.mockResolvedValue([current]);
  api.listAllFavoriteItem.mockResolvedValue([]);
  document.body.innerHTML = "";
});

function mountDialog() {
  return mount(ItemHistoryDialog, { props: { vaultID: "personal", itemID: "github", title: "GitHub" }, attachTo: document.body });
}

describe("Item history", () => {
  it("opens from the ⋯ menu and lists the versions, newest first, with what each changed", async () => {
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" }, attachTo: document.body });
    await wrapper.get('[data-testid="item-actions"]').trigger("click");
    await wrapper.get('[data-testid="context-menu-history"]').trigger("click");
    await flushPromises();
    expect(api.listItemVersions).toHaveBeenCalledWith("personal", "github");
    const dialog = wrapper.get('[data-testid="item-history-dialog"]');
    expect(dialog.text()).toContain("History of “GitHub”");
    expect(wrapper.get('[data-testid="item-version-1"]').text()).toContain("Changed Password");
    expect(wrapper.get('[data-testid="item-version-1"]').text()).toContain("Current");
    expect(wrapper.get('[data-testid="item-version-2"]').text()).toContain("Saved with a vault key you don't have");
    expect(wrapper.get('[data-testid="item-version-2"]').text()).toContain("by Ada");
    expect(wrapper.get('[data-testid="item-version-2"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get('[data-testid="item-version-3"]').text()).toContain("Oldest version kept");
  });

  it("shows a version's values with secrets hidden until revealed, and copies them", async () => {
    api.copyText.mockResolvedValue(undefined);
    const wrapper = mountDialog();
    await flushPromises();
    await wrapper.get('[data-testid="item-version-3"]').trigger("click");
    await flushPromises();
    expect(api.getItemVersion).toHaveBeenCalledWith("personal", "github", "rev-1");
    expect(wrapper.get('[data-testid="item-version-heading"]').text()).toContain("Version 3");
    const password = wrapper.get('[data-testid="item-version-value-Password"]');
    expect(password.text()).not.toContain("old-password");
    expect(wrapper.get('[data-testid="item-version-value-Recovery code"]').text()).not.toContain("old-code");
    await wrapper.get('button[aria-label="Reveal Password"]').trigger("click");
    expect(password.text()).toBe("old-password");
    await wrapper.get('button[aria-label="Copy Recovery code"]').trigger("click");
    await flushPromises();
    expect(api.copyText).toHaveBeenCalledWith("old-code");
  });

  it("restores a version only after confirming", async () => {
    const restored = { ...oldVersion, revision: "rev-4" };
    api.restoreItemVersion.mockResolvedValue(restored);
    const wrapper = mountDialog();
    await flushPromises();
    await wrapper.get('[data-testid="item-version-3"]').trigger("click");
    await flushPromises();
    await wrapper.get('[data-testid="item-version-restore"]').trigger("click");
    expect(api.restoreItemVersion).not.toHaveBeenCalled();
    expect(wrapper.get('[data-testid="item-version-confirm"]').text()).toContain("The current version stays in the history.");
    await wrapper.get('[data-testid="item-version-restore-confirm"]').trigger("click");
    await flushPromises();
    expect(api.restoreItemVersion).toHaveBeenCalledWith("personal", "github", "rev-1");
    expect(store.selectedItem?.revision).toBe("rev-4");
    expect(store.noticeMessage).toBe("Version restored");
    expect(wrapper.emitted("close")).toHaveLength(1);
  });

  it("does not offer to restore the current version", async () => {
    api.getItemVersion.mockResolvedValue(current);
    const wrapper = mountDialog();
    await flushPromises();
    await wrapper.get('[data-testid="item-version-1"]').trigger("click");
    await flushPromises();
    expect(wrapper.find('[data-testid="item-version-restore"]').exists()).toBe(false);
  });

  it("lets a reader view versions but not restore them", async () => {
    api.listItemVersions.mockResolvedValue({ ...history, canRestore: false });
    const wrapper = mountDialog();
    await flushPromises();
    await wrapper.get('[data-testid="item-version-3"]').trigger("click");
    await flushPromises();
    expect(wrapper.find('[data-testid="item-version-restore"]').exists()).toBe(false);
    expect(wrapper.get('[data-testid="item-version-reader"]').text()).toBe("Only owners and editors of this vault can restore a version.");
  });

  it("shows why the history could not load", async () => {
    api.listItemVersions.mockRejectedValue(new Error("Cannot reach the Hisar server."));
    const wrapper = mountDialog();
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe("Cannot reach the Hisar server.");
    expect(wrapper.find('[data-testid="item-history-empty"]').exists()).toBe(false);
  });
});

describe("buildVersionRows and describeVersionChanges", () => {
  it("lists a card's values with its secrets concealed", () => {
    const card = createItem({
      category: "credit-card",
      username: "",
      urls: [],
      card: {
        cardholder: "Ada", type: "Visa", number: "4111111111111111", expiry: "12/30", securityCode: "123", pin: "", street: "", city: "", region: "",
        postalCode: "", country: "", billingAddress: "", brand: "Visa", last4: "1111", numberWarning: "", expiryWarning: "",
      },
    });
    expect(buildVersionRows(card)).toEqual([
      { name: "Title", value: "GitHub", concealed: false },
      { name: "Cardholder", value: "Ada", concealed: false },
      { name: "Type", value: "Visa", concealed: false },
      { name: "Card number", value: "4111111111111111", concealed: true },
      { name: "Expiry", value: "12/30", concealed: false },
      { name: "Security code", value: "123", concealed: true },
    ]);
  });

  it("describes deletions, unavailable versions and versions without changes", () => {
    expect(describeVersionChanges(createVersion({ isDeleted: true }), false)).toBe("Deleted");
    expect(describeVersionChanges(createVersion({ changedFields: ["Title", "Notes"] }), false)).toBe("Changed Title, Notes");
    expect(describeVersionChanges(createVersion({}), false)).toBe("No changes to fields");
    expect(describeVersionChanges(createVersion({}), true)).toBe("Oldest version kept");
  });
});
