import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { allTestVault, createSSHKeyItem, createStatus } from "../testing";
import type { ItemSSHCertificate, SSHCertificateAuthoritySummary, SSHCertificatePolicy } from "../api";

const apiMock = vi.hoisted(() => ({ current: {} as ReturnType<typeof import("../testing").createApiMock> }));

vi.mock("../api", async () => {
  const { createApiMock: createMock } = await import("../testing");
  apiMock.current = createMock();
  return { api: apiMock.current, getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)) };
});

vi.mock("@wailsio/runtime", () => ({ Events: { On: () => () => undefined } }));

const { store } = await import("../store");
const SSHCertificatePanel = (await import("./SSHCertificatePanel.vue")).default;
const { describeExtensions, formatValidity } = await import("../sshCertificates");
const api = apiMock.current;

const policy: SSHCertificatePolicy = {
  defaultPrincipals: ["alper"],
  allowedPrincipals: ["deploy"],
  defaultValiditySeconds: 8 * 3600,
  maximumValiditySeconds: 24 * 3600,
  extensions: ["permit-pty", "permit-port-forwarding", "permit-user-rc"],
  forceCommand: "",
  sourceAddresses: [],
};

const authoritySummary: SSHCertificateAuthoritySummary = {
  vaultId: "team",
  vaultName: "Team",
  itemId: "prod-ca",
  title: "Prod CA",
  fingerprint: "SHA256:ca",
  keyType: "ssh-ed25519",
  policy,
  canIssue: true,
  trustedUserCAKeysLine: "ssh-ed25519 AAAACA Prod CA",
  knownHostsLine: "@cert-authority * ssh-ed25519 AAAACA Prod CA",
};

function createCertificate(overrides: Partial<ItemSSHCertificate> = {}): ItemSSHCertificate {
  return {
    text: "ssh-ed25519-cert-v01@openssh.com AAAACERT alper@example.com (Laptop key)",
    type: "user",
    keyId: "alper@example.com (Laptop key)",
    serial: "42",
    principals: ["alper"],
    validAfter: new Date(Date.now() - 5 * 60_000).toISOString(),
    validBefore: new Date(Date.now() + 8 * 3600_000).toISOString(),
    extensions: ["permit-port-forwarding", "permit-pty", "permit-user-rc"],
    keyFingerprint: "SHA256:hisarTestFingerprint",
    authorityFingerprint: "SHA256:ca",
    authorityTitle: "Prod CA",
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(store, {
    status: createStatus("unlocked"),
    allVault: allTestVault.map((vault) => ({ ...vault })),
    selectedVaultID: "personal",
    listVaultID: "personal",
    allItem: [],
    selectedItem: createSSHKeyItem(),
    errorMessage: "",
    isBusy: false,
  });
});

describe("SSH certificates", () => {
  it("makes a key a certificate authority with the policy the form shows", async () => {
    const authority = createSSHKeyItem({ certificateAuthority: { policy, trustedUserCAKeysLine: "ssh-ed25519 AAAA Laptop key", knownHostsLine: "@cert-authority * ssh-ed25519 AAAA Laptop key" } });
    api.setSSHCertificateAuthority.mockResolvedValue(authority);
    const wrapper = mount(SSHCertificatePanel, { props: { canEdit: true, vaultName: "Personal" }, attachTo: document.body });
    await wrapper.find('[data-testid="ssh-use-as-authority"]').trigger("click");
    await wrapper.find('[data-testid="ssh-authority-principals"]').setValue("alper, deploy alper");
    await wrapper.find('[data-testid="ssh-authority-force-command"]').setValue(" /usr/bin/backup ");
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(api.setSSHCertificateAuthority).toHaveBeenCalledWith("personal", "ssh-1", {
      defaultPrincipals: ["alper", "deploy"],
      allowedPrincipals: [],
      defaultValiditySeconds: 8 * 3600,
      maximumValiditySeconds: 24 * 3600,
      extensions: ["permit-pty", "permit-port-forwarding", "permit-user-rc"],
      forceCommand: "/usr/bin/backup",
      sourceAddresses: [],
    });
    expect(store.selectedItem?.certificateAuthority).toBeTruthy();
    expect(wrapper.find('[data-testid="ssh-trusted-user-ca-line"]').text()).toBe("ssh-ed25519 AAAA Laptop key");
    expect(wrapper.find('[data-testid="ssh-authority-policy"]').text()).toContain("8 hours, at most 1 day");
    wrapper.unmount();
  });

  it("issues a certificate with the authority's defaults and shows it on the key", async () => {
    api.listAllSSHCertificateAuthority.mockResolvedValue([authoritySummary]);
    const certificate = createCertificate({ principals: ["alper", "deploy"] });
    api.issueSSHCertificate.mockResolvedValue({ certificate, isSaved: true, key: createSSHKeyItem({ sshCertificates: [certificate] }) });
    const wrapper = mount(SSHCertificatePanel, { props: { canEdit: true, vaultName: "Personal" }, attachTo: document.body });
    await wrapper.find('[data-testid="ssh-issue-certificate"]').trigger("click");
    await flushPromises();
    expect((wrapper.find('[data-testid="ssh-issue-principal-alper"]').element as HTMLInputElement).checked).toBe(true);
    await wrapper.find('[data-testid="ssh-issue-principal-deploy"]').setValue(true);
    expect(wrapper.find('[data-testid="ssh-issue-summary"]').text()).toBe("A certificate for “Laptop key” as alper, deploy, valid for 8 hours, signed by “Prod CA”.");
    await wrapper.find('[data-testid="ssh-issue-dialog"] form').trigger("submit");
    await flushPromises();
    expect(api.issueSSHCertificate).toHaveBeenCalledWith({
      authorityVaultId: "team",
      authorityItemId: "prod-ca",
      keyVaultId: "personal",
      keyItemId: "ssh-1",
      principals: ["alper", "deploy"],
      validitySeconds: 8 * 3600,
      extensions: ["permit-pty", "permit-port-forwarding", "permit-user-rc"],
      forceCommand: "",
      sourceAddresses: [],
    });
    expect(wrapper.find('[data-testid="ssh-issued-certificate"]').text()).toContain("SSH agent now offers it");
    await wrapper.find('[data-testid="ssh-issue-done"]').trigger("click");
    const rows = wrapper.findAll('[data-testid="ssh-certificate"]');
    expect(rows).toHaveLength(1);
    expect(rows[0].text()).toContain("as alper, deploy · by Prod CA");
    wrapper.unmount();
  });

  it("offers no authority it may not issue with", async () => {
    api.listAllSSHCertificateAuthority.mockResolvedValue([{ ...authoritySummary, canIssue: false }]);
    const wrapper = mount(SSHCertificatePanel, { props: { canEdit: false, vaultName: "Personal" }, attachTo: document.body });
    expect(wrapper.find('[data-testid="ssh-use-as-authority"]').exists()).toBe(false);
    await wrapper.find('[data-testid="ssh-issue-certificate"]').trigger("click");
    await flushPromises();
    expect(wrapper.find('[data-testid="ssh-issue-authority"] option').text()).toContain("only its vault's editors can issue");
    expect(wrapper.find('[data-testid="ssh-issue-confirm"]').attributes("disabled")).toBeDefined();
    wrapper.unmount();
  });

  it("offers a security key SSH key certificates but not to be an authority", async () => {
    store.selectedItem = createSSHKeyItem({ keyType: "sk-ssh-ed25519@openssh.com" });
    const wrapper = mount(SSHCertificatePanel, { props: { canEdit: true, vaultName: "Personal" }, attachTo: document.body });
    expect(wrapper.find('[data-testid="ssh-use-as-authority"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="ssh-issue-certificate"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it("says validities and extensions as the approval does", () => {
    expect([15 * 60, 3600, 8 * 3600, 90 * 60, 86400, 7 * 86400, 36 * 3600].map(formatValidity)).toEqual([
      "15 minutes",
      "1 hour",
      "8 hours",
      "1 hour 30 minutes",
      "1 day",
      "7 days",
      "36 hours",
    ]);
    expect(describeExtensions(["permit-user-rc", "permit-pty", "permit-port-forwarding"])).toBe("Terminal, port forwarding, ~/.ssh/rc");
    expect(describeExtensions([])).toBe("No terminal or forwarding");
  });
});
