import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { allTestVault, createApiMock, createSSHKeyItem, createStatus } from "../testing";
import type { ApprovalEvent } from "../api";

// Security key SSH keys (docs/docs/security/ssh-agent.md#security-key-ssh-keys): made on the connected key from New SSH key, shown as on the key, and signed after
// the approval with a touch (and PIN) the approval window asks for.
const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof createApiMock> }));
const eventListener = vi.hoisted(() => ({ allByName: {} as Record<string, (event: { data: unknown }) => void> }));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return {
    api: apiMock.current,
    getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
    createEmptyItem: () => ({ id: "", revision: "", category: "", title: "", username: "", urls: [], password: "", notes: "", fields: [], publicKey: "", fingerprint: "", keyType: "" }),
  };
});

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (name: string, listener: (event: { data: unknown }) => void) => {
      eventListener.allByName[name] = listener;
      return () => undefined;
    },
  },
}));

const { store } = await import("../store");
const { approvalStore } = await import("../approval");
const SSHKeyForm = (await import("./SSHKeyForm.vue")).default;
const ItemDetailPanel = (await import("./ItemDetailPanel.vue")).default;
const SecurityKeySSHNotice = (await import("./SecurityKeySSHNotice.vue")).default;
const api = apiMock.current;

const securityKeyItem = createSSHKeyItem({
  title: "YubiKey 5C",
  keyType: "sk-ssh-ed25519@openssh.com",
  publicKey: "sk-ssh-ed25519@openssh.com AAAAGnNrLXNzaC1lZDI1NTE5QG9wZW5zc2guY29t YubiKey 5C",
  sshSecurityKey: { application: "ssh:", isTouchRequired: true, isPINRequired: true, isResident: false },
});

beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(store, {
    status: { ...createStatus("unlocked"), securityKeySSHAvailable: true },
    allVault: allTestVault.map((vault) => ({ ...vault })),
    selectedVaultID: "personal",
    listVaultID: "personal",
    allItem: [],
    selectedItem: null,
    editorMode: "create-ssh-key",
    errorMessage: "",
    noticeMessage: "",
    isBusy: false,
    editorDraft: null,
    discardDraftPrompt: null,
  });
  approvalStore.failureMessage = "";
});

describe("SSHKeyForm with a security key", () => {
  it("offers the security key only where this computer can use one", () => {
    store.status = { ...createStatus("unlocked"), securityKeySSHAvailable: false };
    expect(mount(SSHKeyForm).findAll('[role="tab"]').map((tab) => tab.text())).toEqual(["Generate", "Import"]);
    store.status = { ...createStatus("unlocked"), securityKeySSHAvailable: true };
    expect(mount(SSHKeyForm).findAll('[role="tab"]').map((tab) => tab.text())).toEqual(["Generate", "Import", "Security key"]);
  });

  it("makes the key on the security key, asking for its PIN when the key has one", async () => {
    api.createSecurityKeySSHKey.mockRejectedValueOnce(new Error("enter your security key's PIN")).mockResolvedValue(securityKeyItem);
    api.listAllItem.mockResolvedValue([securityKeyItem]);
    const wrapper = mount(SSHKeyForm);
    await wrapper.find('[data-testid="ssh-tab-security-key"]').trigger("click");
    expect(wrapper.text()).toContain("Ed25519-SK");
    await wrapper.find('input[name="title"]').setValue("YubiKey 5C");
    await wrapper.find('[data-testid="ssh-security-key-pin-required"]').setValue(true);
    await wrapper.find('[data-testid="ssh-security-key-resident"]').setValue(true);
    await wrapper.find('input[value="ecdsa"]').setValue(true);
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(api.createSecurityKeySSHKey).toHaveBeenLastCalledWith({
      vaultID: "personal", title: "YubiKey 5C", keyType: "ecdsa", isResident: true, isPINRequired: true, residentUserName: "", pin: "",
    });
    const pinInput = wrapper.find('[data-testid="ssh-security-key-pin"]');
    expect(pinInput.exists()).toBe(true);
    expect(store.errorMessage).toBe("");
    await pinInput.setValue("123456");
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(api.createSecurityKeySSHKey).toHaveBeenLastCalledWith(expect.objectContaining({ pin: "123456" }));
    expect(store.selectedItem).toEqual(securityKeyItem);
    expect(store.editorMode).toBe("view");
  });

  it("says what went wrong, and cancels the wait for a touch", async () => {
    api.createSecurityKeySSHKey.mockRejectedValueOnce(new Error("this security key cannot make Ed25519 SSH keys; choose ECDSA"));
    const wrapper = mount(SSHKeyForm);
    await wrapper.find('[data-testid="ssh-tab-security-key"]').trigger("click");
    await wrapper.find('input[name="title"]').setValue("Key");
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper.find('[data-testid="ssh-security-key-error"]').text()).toContain("choose ECDSA");

    api.createSecurityKeySSHKey.mockReturnValue(new Promise(() => undefined));
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper.find('[data-testid="ssh-security-key-waiting"]').text()).toContain("Connect your security key");
    eventListener.allByName["security-key-touch"]?.({ data: null });
    await flushPromises();
    expect(wrapper.find('[data-testid="ssh-security-key-waiting"]').text()).toBe("Touch your security key.");
    await wrapper.find('[data-testid="ssh-security-key-cancel"]').trigger("click");
    expect(api.cancelSecurityKey).toHaveBeenCalled();
  });
});

describe("Security key SSH key detail", () => {
  it("says the private key is on the security key and what signing takes", () => {
    store.selectedItem = securityKeyItem;
    const wrapper = mount(ItemDetailPanel, { props: { canEdit: true, vaultName: "Personal", vaultType: "personal" } });
    expect(wrapper.text()).toContain("Ed25519-SK");
    expect(wrapper.find('[data-testid="ssh-security-key"]').text()).toContain("On your security key");
    expect(wrapper.find('[data-testid="ssh-security-key-requirements"]').text()).toBe("Signs after its PIN and a touch. It must be plugged into this computer.");
    expect(wrapper.text()).not.toContain("Never leaves Hisar; the SSH agent uses it");
  });
});

function createNotice(step: string): ApprovalEvent {
  return {
    requestID: "notice", kind: "security-key-ssh", securityKeyStep: step, keyTitle: "YubiKey 5C", appName: "Terminal", clientName: "ssh",
    action: "push to", target: "github.com", isSecurityKeySSHKey: true, isSecurityKeyPINRequired: step === "pin",
  } as ApprovalEvent;
}

describe("SecurityKeySSHNotice", () => {
  it("asks for the touch, names the requester and cancels", async () => {
    const wrapper = mount(SecurityKeySSHNotice, { props: { approval: createNotice("touch") } });
    expect(wrapper.find("h1").text()).toBe("Touch your security key");
    expect(wrapper.find('[data-testid="security-key-ssh-purpose"]').text()).toBe("Terminal wants to push to github.com");
    expect(wrapper.find('[data-testid="security-key-ssh-pin-form"]').exists()).toBe(false);
    await wrapper.find('[data-testid="security-key-ssh-cancel"]').trigger("click");
    expect(wrapper.emitted("deny")).toHaveLength(1);
  });

  it("sends the PIN the key asks for, and asks to connect a missing key", async () => {
    const wrapper = mount(SecurityKeySSHNotice, { props: { approval: createNotice("pin") } });
    expect(wrapper.find("h1").text()).toBe("Enter your security key’s PIN");
    await wrapper.find('[data-testid="security-key-ssh-pin"]').setValue("4321");
    await wrapper.find('[data-testid="security-key-ssh-pin-form"]').trigger("submit");
    expect(api.respondApprovalWithSecurityKey).toHaveBeenCalledWith("notice", "4321", false);
    await wrapper.setProps({ approval: createNotice("connect") });
    expect(wrapper.find("h1").text()).toBe("Connect your security key");
    expect(wrapper.find('[data-testid="security-key-ssh-step"]').text()).toContain("Plug in the security key that holds “YubiKey 5C”");
  });
});
