import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { api as mockedApi, type ServiceAccount } from "../api";
import { store } from "../store";
import ServiceAccountsSection from "./ServiceAccountsSection.vue";

vi.mock("../api", async () => {
  const { createApiMock } = await import("../testing");
  return {
    api: createApiMock(),
    getErrorMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
  };
});

const api = vi.mocked(mockedApi);

function createServiceAccount(overrides: Partial<ServiceAccount> = {}): ServiceAccount {
  return {
    id: "sa-1",
    name: "GitHub deploy",
    createdAt: "2026-12-01T00:00:00Z",
    expiresAt: "2027-03-01T00:00:00Z",
    lastUsedAt: "",
    isExpired: false,
    requireApproval: false,
    vaults: [{ vaultId: "vault-deploy", vaultName: "Deploy", isOutdated: false }],
    ...overrides,
  };
}

async function mountSection(): Promise<VueWrapper> {
  const wrapper = mount(ServiceAccountsSection, { attachTo: document.body });
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  vi.clearAllMocks();
  store.allVault = [
    { id: "vault-deploy", name: "Deploy", type: "shared", role: "owner" },
    { id: "vault-personal", name: "Personal", type: "personal", role: "owner" },
    { id: "vault-read", name: "Team", type: "shared", role: "reader" },
  ] as typeof store.allVault;
  api.listAllServiceAccount.mockResolvedValue([]);
  api.listAllServiceAccountApproval.mockResolvedValue([]);
});

describe("service accounts", () => {
  it("lists service accounts with their vaults and whether they require approval", async () => {
    api.listAllServiceAccount.mockResolvedValue([createServiceAccount({ requireApproval: true })]);
    const wrapper = await mountSection();
    const row = wrapper.find('[data-testid="service-account-sa-1"]');
    expect(row.text()).toContain("GitHub deploy");
    expect(row.text()).toContain("Requires approval");
    expect(row.text()).toContain("Reads Deploy");
    expect(row.text()).toContain("Never used");
    expect(wrapper.find('[data-testid="require-approval-sa-1"]').exists()).toBe(false);
  });

  it("offers only shared vaults the user owns and shows the token once with a warning", async () => {
    api.createServiceAccount.mockResolvedValue({ serviceAccount: createServiceAccount({ requireApproval: true }), token: "hisar_sa1.token", grantErrors: [] });
    const wrapper = await mountSection();
    await wrapper.find('[data-testid="create-service-account"]').trigger("click");
    expect(wrapper.find('[data-testid="service-account-vault-vault-deploy"]').exists()).toBe(true);
    expect(wrapper.find('[data-testid="service-account-vault-vault-personal"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="service-account-vault-vault-read"]').exists()).toBe(false);

    await wrapper.find('input[name="serviceAccountName"]').setValue("GitHub deploy");
    await wrapper.find('[data-testid="service-account-require-approval"]').setValue(true);
    await wrapper.find('[data-testid="service-account-vault-vault-deploy"]').setValue(true);
    await wrapper.find('[data-testid="create-service-account-form"] form').trigger("submit");
    await flushPromises();

    expect(api.createServiceAccount).toHaveBeenCalledWith("GitHub deploy", 90, true, ["vault-deploy"]);
    const token = wrapper.find('[data-testid="service-account-token"]');
    expect(token.text()).toContain("hisar_sa1.token");
    expect(token.text()).toContain("Anyone with this token can read these vaults until it expires. Hisar shows it only now.");

    await wrapper.find('[data-testid="copy-service-account-token"]').trigger("click");
    expect(api.copyText).toHaveBeenCalledWith("hisar_sa1.token");

    await wrapper.find('[data-testid="dismiss-service-account-token"]').trigger("click");
    expect(wrapper.find('[data-testid="service-account-token"]').exists()).toBe(false);
    expect(wrapper.text()).not.toContain("hisar_sa1.token");
  });

  it("turns approval on only after confirming, and deletes after confirming", async () => {
    api.listAllServiceAccount.mockResolvedValue([createServiceAccount()]);
    const wrapper = await mountSection();
    await wrapper.find('[data-testid="require-approval-sa-1"]').trigger("click");
    expect(wrapper.text()).toContain("This can't be turned off.");
    await wrapper.find('[data-testid="confirm-require-approval"]').trigger("click");
    await flushPromises();
    expect(api.requireServiceAccountApproval).toHaveBeenCalledWith("sa-1");

    await wrapper.find('[data-testid="delete-service-account-sa-1"]').trigger("click");
    await wrapper.find('[data-testid="confirm-delete-service-account"]').trigger("click");
    await flushPromises();
    expect(api.deleteServiceAccount).toHaveBeenCalledWith("sa-1");
  });

  it("approves and denies waiting sign-ins", async () => {
    api.listAllServiceAccountApproval.mockResolvedValue([
      {
        requestId: "request-1",
        serviceAccountName: "GitHub deploy",
        vaultNames: ["Deploy"],
        host: "203.0.113.7",
        context: "GitHub Actions · acme/api",
        createdAt: "2027-01-01T00:00:00Z",
        expiresAt: "2099-01-01T00:03:00Z",
      },
    ]);
    const wrapper = await mountSection();
    const approval = wrapper.find('[data-testid="service-account-approval-request-1"]');
    expect(approval.text()).toContain("GitHub deploy wants to sign in");
    expect(approval.text()).toContain("203.0.113.7");
    expect(approval.text()).toContain("Reported by the runner: GitHub Actions · acme/api");

    await wrapper.find('[data-testid="approve-service-account-approval-request-1"]').trigger("click");
    await flushPromises();
    expect(api.answerServiceAccountApproval).toHaveBeenCalledWith("request-1", true, "");

    await wrapper.find('[data-testid="deny-service-account-approval-request-1"]').trigger("click");
    await flushPromises();
    expect(api.answerServiceAccountApproval).toHaveBeenCalledWith("request-1", false, "");
  });
});
