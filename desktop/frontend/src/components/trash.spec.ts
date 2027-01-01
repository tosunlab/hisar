import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { allTestVault, createApiMock, createItem } from "../testing";
import { formatRestorableFor } from "../util";

const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof createApiMock> }));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return {
    api: apiMock.current,
    getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
  };
});

vi.mock("@wailsio/runtime", () => ({ Events: { On: () => () => undefined } }));

const { deleteItem, openRecentlyDeleted, store } = await import("../store");
const AppNotice = (await import("./AppNotice.vue")).default;
const ConfirmDeleteDialog = (await import("./ConfirmDeleteDialog.vue")).default;
const RecentlyDeletedPanel = (await import("./RecentlyDeletedPanel.vue")).default;
const VaultMenu = (await import("./VaultMenu.vue")).default;
const api = apiMock.current;
enableAutoUnmount(afterEach);

const github = createItem({ id: "item-1", title: "GitHub" });

function createTrashedItem(deletedAt: string): { item: ReturnType<typeof createItem>; deletedAt: string; expiresAt: string } {
  return { item: github, deletedAt, expiresAt: new Date(new Date(deletedAt).getTime() + 30 * 86400000).toISOString() };
}

describe("Recently deleted", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(store, {
      allVault: [{ ...allTestVault[0], itemCount: 1 }, { id: "work", name: "Work", type: "shared", role: "reader", itemCount: 0 }],
      selectedVaultID: "personal",
      listVaultID: "personal",
      allItem: [github],
      selectedItem: null,
      errorMessage: "",
      noticeMessage: "",
      noticeAction: null,
      recentlyDeletedVaultID: "",
      allTrashedItem: [],
      isBusy: false,
    });
  });

  it("says a deleted item can be restored for 30 days", () => {
    const wrapper = mount(ConfirmDeleteDialog, { props: { vaultID: "personal", itemID: "item-1", title: "GitHub" } });
    expect(wrapper.text()).toContain("You can restore it from Recently deleted for 30 days.");
    expect(wrapper.text()).not.toContain("can't be undone");
  });

  it("undoes a deletion from the notice", async () => {
    api.deleteItem.mockResolvedValue(undefined);
    api.restoreItem.mockResolvedValue(github);
    api.listAllItem.mockResolvedValue([github]);
    const notice = mount(AppNotice);
    expect(await deleteItem("item-1", "personal")).toBe(true);
    await flushPromises();
    expect(store.allItem).toEqual([]);
    expect(notice.find('[data-testid="notice"]').text()).toContain("Deleted");
    await notice.find('[data-testid="notice-action"]').trigger("click");
    await flushPromises();
    expect(api.restoreItem).toHaveBeenCalledWith("personal", "item-1");
    expect(store.allItem.map((vaultItem) => vaultItem.id)).toEqual(["item-1"]);
    expect(notice.find('[data-testid="notice"]').text()).toContain("Restored GitHub");
    expect(notice.find('[data-testid="notice-action"]').exists()).toBe(false);
  });

  it("shows a failed undo in the notice", async () => {
    api.deleteItem.mockResolvedValue(undefined);
    api.restoreItem.mockRejectedValue(new Error("update the Hisar server to restore deleted items"));
    const notice = mount(AppNotice);
    await deleteItem("item-1", "personal");
    await notice.find('[data-testid="notice-action"]').trigger("click");
    await flushPromises();
    expect(notice.find('[role="alert"]').text()).toContain("update the Hisar server to restore deleted items");
  });

  it("opens from the vault menu and restores an item", async () => {
    api.listAllTrashedItem.mockResolvedValue([createTrashedItem(new Date().toISOString())]);
    api.restoreItem.mockResolvedValue(github);
    api.listAllItem.mockResolvedValue([github]);
    store.allItem = [];
    const menu = mount(VaultMenu, { props: { vault: store.allVault[0], x: 0, y: 0 }, attachTo: document.body });
    expect(menu.findAll('[role="menuitem"]').map((action) => action.text())[0]).toBe("Recently deleted…");
    await menu.find('[data-testid="vault-menu-recently-deleted"]').trigger("click");
    await flushPromises();
    expect(api.listAllTrashedItem).toHaveBeenCalledWith("personal");
    const panel = mount(RecentlyDeletedPanel);
    expect(panel.text()).toContain("Recently deleted in Personal");
    expect(panel.find('[data-testid="recently-deleted-row"]').text()).toContain("30 days left to restore");
    await panel.find('[data-testid="restore-item-item-1"]').trigger("click");
    await flushPromises();
    expect(api.restoreItem).toHaveBeenCalledWith("personal", "item-1");
    expect(store.allTrashedItem).toEqual([]);
    expect(store.allItem.map((vaultItem) => vaultItem.id)).toEqual(["item-1"]);
    expect(store.allVault[0].itemCount).toBe(1);
    expect(panel.find('[data-testid="recently-deleted-empty"]').text()).toBe("No recently deleted items.");
  });

  it("lists without Restore for a reader", async () => {
    api.listAllTrashedItem.mockResolvedValue([createTrashedItem(new Date().toISOString())]);
    await openRecentlyDeleted("work");
    const panel = mount(RecentlyDeletedPanel);
    expect(panel.find('[data-testid="recently-deleted-row"]').exists()).toBe(true);
    expect(panel.find('[data-testid="restore-item-item-1"]').exists()).toBe(false);
    expect(panel.text()).toContain("Readers can't restore items.");
  });

  it("counts the days left to restore", () => {
    const now = new Date("2026-01-01T00:00:00Z");
    expect(formatRestorableFor("2026-01-31T00:00:00Z", now)).toBe("30 days left to restore");
    expect(formatRestorableFor("2026-01-01T12:00:00Z", now)).toBe("1 day left to restore");
    expect(formatRestorableFor("2025-12-31T00:00:00Z", now)).toBe("Can no longer be restored");
  });
});
