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

const { store, showAttachmentProgress, showDroppedAttachments } = await import("../store");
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
    savedAttachment: null,
    attachmentProgress: null,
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
    expect(wrapper.get('[role="dialog"]').text()).toContain("It is removed from Work for everyone with access to the vault. It can't be undone.");
    await wrapper.get('[data-testid="confirm-remove-attachment"]').trigger("click");
    await flushPromises();
    expect(api.removeAttachment).toHaveBeenCalledWith("personal", "server", "attachment-1");
    expect(store.selectedItem?.attachments).toEqual([]);
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("is a drop target for a writer only, naming the vault and item", () => {
    const writer = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    const section = writer.get('[data-testid="attachment-section"]');
    expect(section.attributes("data-file-drop-target")).toBe("");
    expect(section.attributes("data-vault-id")).toBe("personal");
    expect(section.attributes("data-item-id")).toBe("server");
    writer.unmount();
    const reader = mount(ItemDetailPanel, { props: { canEdit: false, vaultName: "Work", vaultType: "shared" } });
    expect(reader.get('[data-testid="attachment-section"]').attributes("data-file-drop-target")).toBeUndefined();
    reader.unmount();
  });

  it("shows the progress of the item's upload until it ends", async () => {
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    const progress = { vaultID: "personal", itemID: "server", attachmentID: "", name: "backup.tar", direction: "upload", done: 25, total: 100 };
    showAttachmentProgress(progress);
    await flushPromises();
    expect(wrapper.get('[data-testid="attachment-progress"]').text()).toContain("Encrypting and uploading backup.tar…");
    expect(wrapper.get("progress").attributes("value")).toBe("25");
    showAttachmentProgress({ ...progress, itemID: "other" });
    await flushPromises();
    expect(wrapper.find('[data-testid="attachment-progress"]').exists()).toBe(false);
    showAttachmentProgress({ ...progress, done: 100 });
    await flushPromises();
    expect(wrapper.find('[data-testid="attachment-progress"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("offers to show a saved attachment in its folder", async () => {
    api.saveAttachment.mockResolvedValueOnce("/Users/alice/Downloads/id_ed25519.pub");
    api.revealSavedAttachment.mockResolvedValueOnce(undefined);
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    expect(wrapper.find('[data-testid="reveal-attachment"]').exists()).toBe(false);
    await wrapper.get('[data-testid="save-attachment"]').trigger("click");
    await flushPromises();
    await wrapper.get('[data-testid="reveal-attachment"]').trigger("click");
    await flushPromises();
    expect(api.revealSavedAttachment).toHaveBeenCalledWith("/Users/alice/Downloads/id_ed25519.pub");
    wrapper.unmount();
  });

  it("shows the item after dropped files were attached, and the error when they were not", async () => {
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    showDroppedAttachments({ vaultID: "personal", itemID: "server", item: createItem({ id: "server", attachments: [keyFile, { ...keyFile, id: "attachment-2", name: "scan.pdf" }] }), error: "" });
    await flushPromises();
    expect(store.selectedItem?.attachments).toHaveLength(2);
    expect(store.noticeMessage).toBe("Files attached");
    showDroppedAttachments({ vaultID: "personal", itemID: "server", item: null, error: "a file can be at most 100 MB" });
    expect(store.noticeKind).toBe("error");
    expect(store.noticeMessage).toContain("100 MB");
    wrapper.unmount();
  });

  it("stops offering to attach once the item has 64 attachments", () => {
    store.selectedItem = createItem({ id: "server", attachments: Array.from({ length: 64 }, (_, index) => ({ ...keyFile, id: `a${index}`, name: `file ${index}` })) });
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    expect(wrapper.get('[data-testid="add-attachment"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get('[data-testid="attachment-hint"]').text()).toContain("as many attachments as it can have");
    expect(wrapper.get('[data-testid="attachment-section"]').attributes("data-file-drop-target")).toBeUndefined();
    wrapper.unmount();
  });

  it("shows no attachment section to a reader of an item without attachments", () => {
    store.selectedItem = createItem({ id: "server", attachments: [] });
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: false, vaultName: "Work", vaultType: "shared" } });
    expect(wrapper.find('[data-testid="attachment-section"]').exists()).toBe(false);
    wrapper.unmount();
  });
});
