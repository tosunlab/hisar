import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { allTestVault, createApiMock, createItem, createStatus } from "../testing";

const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof createApiMock> }));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return {
    api: apiMock.current,
    getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
    createEmptyItem: () => createItem({ id: "", revision: "", title: "", username: "", urls: [] }),
  };
});

const { store } = await import("../store");
const ItemDetailPanel = (await import("./ItemDetailPanel.vue")).default;
const api = apiMock.current;

const keyFile = { id: "attachment-1", name: "id_ed25519.pub", size: 2048, createdAt: "2026-12-01T09:00:00Z" };

beforeEach(() => {
  vi.clearAllMocks();
  const selectedItem = createItem({ id: "server", attachments: [keyFile] });
  Object.assign(store, {
    status: createStatus("unlocked"),
    allVault: allTestVault.map((vault) => ({ ...vault })),
    selectedVaultID: "personal",
    listVaultID: "personal",
    allItem: [selectedItem],
    selectedItem,
    editorMode: "view",
    errorMessage: "",
    noticeMessage: "",
    isBusy: false,
  });
});

describe("attachments in the item view", () => {
  it("lists each attachment with its name and size", () => {
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    expect(wrapper.get('[data-testid="attachment-name"]').text()).toBe("id_ed25519.pub");
    expect(wrapper.get('[data-testid="attachment-size"]').text()).toBe("2.0 KB");
    wrapper.unmount();
  });

  it("attaches a file chosen in the native dialog", async () => {
    api.addAttachment.mockResolvedValueOnce(createItem({ id: "server", attachments: [keyFile, { ...keyFile, id: "attachment-2", name: "notes.txt" }] }));
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    await wrapper.get('[data-testid="add-attachment"]').trigger("click");
    await flushPromises();
    expect(api.addAttachment).toHaveBeenCalledWith("personal", "server");
    expect(store.selectedItem?.attachments).toHaveLength(2);
    expect(store.noticeMessage).toBe("File attached");
    wrapper.unmount();
  });

  it("saves an attachment through the native dialog", async () => {
    api.saveAttachment.mockResolvedValueOnce("/Users/alice/Downloads/id_ed25519.pub");
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: false, vaultName: "Work", vaultType: "shared" } });
    await wrapper.get('[data-testid="save-attachment"]').trigger("click");
    await flushPromises();
    expect(api.saveAttachment).toHaveBeenCalledWith("personal", "server", "attachment-1");
    expect(wrapper.find('[data-testid="remove-attachment"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="add-attachment"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("removes an attachment after confirming", async () => {
    api.removeAttachment.mockResolvedValueOnce(createItem({ id: "server", attachments: [] }));
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Work", vaultType: "shared" }, attachTo: document.body });
    await wrapper.get('[data-testid="remove-attachment"]').trigger("click");
    expect(wrapper.get('[role="dialog"]').text()).toContain("It is removed from Work for everyone with access.");
    await wrapper.get('[data-testid="confirm-remove-attachment"]').trigger("click");
    await flushPromises();
    expect(api.removeAttachment).toHaveBeenCalledWith("personal", "server", "attachment-1");
    expect(store.selectedItem?.attachments).toEqual([]);
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("shows no attachment section to a reader of an item without attachments", () => {
    store.selectedItem = createItem({ id: "server", attachments: [] });
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: false, vaultName: "Work", vaultType: "shared" } });
    expect(wrapper.find('[data-testid="attachment-section"]').exists()).toBe(false);
    wrapper.unmount();
  });
});
