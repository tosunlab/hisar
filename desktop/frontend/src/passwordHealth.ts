import { reactive } from "vue";
import { api, getErrorMessage, type PasswordHealth, type PasswordHealthReference } from "./api";
import { showItem } from "./store";

// passwordHealth is the Password health panel: the report the backend computed on this device, and the device's breach
// check setting. generation grows whenever the report is forgotten, so an answer for an earlier session is dropped.
export const passwordHealth = reactive({
  isOpen: false,
  isLoading: false,
  report: null as PasswordHealth | null,
  errorMessage: "",
  isBreachCheckEnabled: false,
  settingErrorMessage: "",
  generation: 0,
});

export async function loadPasswordHealth(): Promise<void> {
  const generation = passwordHealth.generation;
  passwordHealth.isLoading = true;
  passwordHealth.errorMessage = "";
  try {
    const report = await api.getPasswordHealth();
    if (generation === passwordHealth.generation) passwordHealth.report = report;
  } catch (error) {
    if (generation === passwordHealth.generation) passwordHealth.errorMessage = getErrorMessage(error);
  } finally {
    if (generation === passwordHealth.generation) passwordHealth.isLoading = false;
  }
}

export function openPasswordHealth(): Promise<void> {
  passwordHealth.isOpen = true;
  return loadPasswordHealth();
}

export function closePasswordHealth(): void {
  passwordHealth.isOpen = false;
}

// openPasswordHealthItem shows a reported item in its vault; the panel closes so the item is in view.
export function openPasswordHealthItem(reference: PasswordHealthReference): Promise<void> {
  closePasswordHealth();
  return showItem({ vaultID: reference.vaultId, itemID: reference.itemId, isEditing: false });
}

// forgetPasswordHealth drops the report when Hisar locks or signs out; it names items.
export function forgetPasswordHealth(): void {
  passwordHealth.generation += 1;
  passwordHealth.isOpen = false;
  passwordHealth.isLoading = false;
  passwordHealth.report = null;
  passwordHealth.errorMessage = "";
}

export async function loadBreachCheckSetting(): Promise<void> {
  try {
    passwordHealth.isBreachCheckEnabled = await api.isBreachCheckEnabled();
  } catch (error) {
    passwordHealth.settingErrorMessage = getErrorMessage(error);
  }
}

export async function setBreachCheckEnabled(isEnabled: boolean): Promise<void> {
  passwordHealth.settingErrorMessage = "";
  const previous = passwordHealth.isBreachCheckEnabled;
  passwordHealth.isBreachCheckEnabled = isEnabled;
  try {
    await api.setBreachCheckEnabled(isEnabled);
  } catch (error) {
    passwordHealth.isBreachCheckEnabled = previous;
    passwordHealth.settingErrorMessage = getErrorMessage(error);
  }
}
