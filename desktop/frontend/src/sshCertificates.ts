// SSH certificate authorities (docs/docs/security/ssh-agent.md#ssh-certificates): the extensions a policy grants, validities in words, and certificate times.

// allSSHExtension are OpenSSH's user certificate extensions in the order the apps show them, as core/sshcert lists them.
export const allSSHExtension = [
  { id: "permit-pty", label: "Terminal" },
  { id: "permit-port-forwarding", label: "Port forwarding" },
  { id: "permit-agent-forwarding", label: "Agent forwarding" },
  { id: "permit-X11-forwarding", label: "X11 forwarding" },
  { id: "permit-user-rc", label: "~/.ssh/rc" },
] as const;

export const defaultSSHExtensionIDs = ["permit-pty", "permit-port-forwarding", "permit-user-rc"];

// allValidityChoice are the validities the editors offer, in seconds.
export const allValidityChoice = [15 * 60, 60 * 60, 4 * 3600, 8 * 3600, 12 * 3600, 24 * 3600, 7 * 86400, 31 * 86400];

function countUnit(count: number, unit: string): string {
  return `${count} ${unit}${count === 1 ? "" : "s"}`;
}

// formatValidity says a validity in words as Go's sshcert.FormatValidity does: "8 hours", "30 minutes", "7 days".
export function formatValidity(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  if (minutes >= 1440 && minutes % 1440 === 0) return countUnit(minutes / 1440, "day");
  if (minutes < 60) return countUnit(minutes, "minute");
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0 ? countUnit(hours, "hour") : `${countUnit(hours, "hour")} ${countUnit(rest, "minute")}`;
}

// describeExtensions names what a certificate allows: "Terminal, port forwarding" or "No terminal or forwarding".
export function describeExtensions(extensionIDs: string[] | null | undefined): string {
  const labels = allSSHExtension.filter((extension) => (extensionIDs ?? []).includes(extension.id)).map((extension) => extension.label);
  if (labels.length === 0) return "No terminal or forwarding";
  return labels.map((label, index) => (index === 0 ? label : label.charAt(0) === "~" ? label : label.toLowerCase())).join(", ");
}

// formatCertificateExpiry says when a certificate expires, relative to now: "Expires in 7 hours (18:42)".
export function formatCertificateExpiry(validBefore: string, now = new Date()): string {
  const expiry = new Date(validBefore);
  const remainingSeconds = Math.max(0, Math.round((expiry.getTime() - now.getTime()) / 1000));
  const time = expiry.toLocaleString(undefined, remainingSeconds < 86400 ? { hour: "2-digit", minute: "2-digit" } : { dateStyle: "medium", timeStyle: "short" });
  if (remainingSeconds < 60) return `Expires now (${time})`;
  const approximate = remainingSeconds < 3600 ? Math.round(remainingSeconds / 60) * 60 : remainingSeconds < 86400 ? Math.round(remainingSeconds / 3600) * 3600 : Math.round(remainingSeconds / 86400) * 86400;
  return `Expires in ${formatValidity(approximate)} (${time})`;
}

// splitList reads a comma- or space-separated list a person typed.
export function splitList(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((value) => value.trim())
    .filter((value, index, all) => value !== "" && all.indexOf(value) === index);
}
