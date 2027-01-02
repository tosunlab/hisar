package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/clisocket"
	"github.com/tryhisar/hisar/core/sshcert"
)

const (
	shareLinkWarning     = "Anyone with the link can read these until it expires or its views run out."
	commandLineAllowance = "Read secrets and one-time codes\nAdd, change and delete items\nManage vaults, sharing, invitations, organizations and devices\nShare links and exports still ask each time."
	plainExportWarning   = "The file will hold every password, one-time code secret and SSH private key in plain text."
)

func (approver *Approver) buildCommandLineEvent(requestID string, request clisocket.ApprovalRequest) ApprovalEvent {
	event := ApprovalEvent{
		RequestID:         requestID,
		Kind:              ApprovalKindCommandLine,
		AppName:           commandLineClientName,
		ClientName:        commandLineClientName,
		ClientPath:        request.ClientPath,
		TerminalName:      request.TerminalName,
		Coverage:          string(request.Coverage),
		Allowance:         commandLineAllowance,
		IsTouchIDApproval: approver.IsTouchIDApproval(),
		TimeoutAt:         approver.config.Now().Add(approver.config.Timeout).UTC().Format(time.RFC3339),
		SecretNames:       []string{},
		ChainProcesses:    []ChainProcess{},
	}
	if request.IsSecretRequest {
		event.Action = describeSecretAction(len(request.SecretNames), len(request.CommandLine) > 0)
		event.CommandLine = formatCommandLine(request.CommandLine)
		event.SecretNames, event.MoreSecretCount = limitSecretName(request.SecretNames)
	}
	if request.ShareLink != nil {
		applyShareLink(&event, request.ShareLink)
	}
	if request.ServiceAccount != nil {
		applyServiceAccount(&event, request.ServiceAccount)
	}
	if request.SSHCertificate != nil {
		applySSHCertificate(&event, request.SSHCertificate)
	}
	if request.Export != nil {
		event.Action = "export all your vaults"
		event.CommandLine = "Encrypted with an export passphrase · " + request.Export.Path
		if request.Export.IsPlain {
			event.CommandLine = "Plain JSON, not encrypted · " + request.Export.Path
			event.Warning = plainExportWarning
		}
	}
	if requester, isResolved := approver.resolveRequester(request.ClientPID); isResolved {
		applyRequester(&event, requester)
	}
	event.Lifetime = describeCommandLineLifetime(event)
	approver.setUnlockState(&event)
	return event
}

// describeCommandLineLifetime is how long approving a command-line request lets its terminal, app or connection use
// Hisar without asking: clisocket records the approval for its Coverage, share links and exports included.
func describeCommandLineLifetime(event ApprovalEvent) string {
	minutes := int(clisocket.DefaultApprovalLifetime / time.Minute)
	switch clisocket.ApprovalCoverage(event.Coverage) {
	case clisocket.CoverageApp:
		return fmt.Sprintf("until %d minutes after the last request from %s, or until Hisar locks", minutes, describeInlineAppName(event))
	case clisocket.CoverageConnection:
		return fmt.Sprintf("for this connection only, at most until %d minutes after its last request or until Hisar locks", minutes)
	}
	return fmt.Sprintf("until %d minutes after this terminal’s last command, or until Hisar locks", minutes)
}

// applyShareLink shows what a share link hands out: the item, its fields, the link's limits, and that anyone with it
// can read them. The title is empty when Hisar was locked and a launcher named the item by ID only.
func applyShareLink(event *ApprovalEvent, shareLink *clisocket.ShareLinkDescription) {
	event.Action = "create a share link for an item"
	if shareLink.Title != "" {
		event.Action = fmt.Sprintf("create a share link for “%s”", truncateText(shareLink.Title, maximumSecretNameCount))
	}
	event.CommandLine = shareLink.Detail
	event.SecretNames, event.MoreSecretCount = limitSecretName(shareLink.FieldLabels)
	event.Warning = shareLinkWarning
}

// applyServiceAccount says what a service account creation or grant lets its token read without the user (docs/docs/security/service-accounts.md), in
// the purpose sentence and the warning, which every phone shows, older ones included.
func applyServiceAccount(event *ApprovalEvent, serviceAccount *clisocket.ServiceAccountDescription) {
	name := truncateText(serviceAccount.Name, maximumSecretNameCount)
	approvalSentence := "Its sign-ins don't wait for your approval."
	if serviceAccount.IsApprovalRequired {
		approvalSentence = "Each of its sign-ins waits for your approval."
	}
	if serviceAccount.IsCreating {
		event.Action = fmt.Sprintf("create the service account “%s” that expires in %s", name, describeDays(serviceAccount.LifetimeDays))
		event.Warning = "Its token can read every vault you give it, without you, until it expires or is deleted. " + approvalSentence
		return
	}
	vaultName := truncateText(serviceAccount.VaultName, maximumSecretNameCount)
	event.Action = fmt.Sprintf("give the service account “%s” the vault “%s”", name, vaultName)
	event.Warning = fmt.Sprintf("Its token can then read %s without you until it expires or is deleted. %s", vaultName, approvalSentence)
}

// applySSHCertificate says what a certificate about to be signed lets its key do (docs/docs/security/ssh-agent.md#ssh-certificates): the purpose names the key, the
// principals, the validity and the authority; the detail line its restrictions, and the warning that it can't be taken
// back before it expires. The phone shows all three, older phones included.
func applySSHCertificate(event *ApprovalEvent, certificate *clisocket.SSHCertificateDescription) {
	authority := truncateText(certificate.AuthorityTitle, maximumSecretNameCount)
	principals := describePrincipals(certificate.Principals)
	validity := sshcert.FormatValidity(certificate.Validity)
	if certificate.IsHost {
		event.Action = fmt.Sprintf("issue a host certificate for %s, valid for %s, signed by “%s”", principals, validity, authority)
		event.CommandLine = "Host key " + certificate.HostFingerprint
		event.Warning = fmt.Sprintf("Computers that trust “%s” will accept this host key as %s until the certificate expires.", authority, principals)
		return
	}
	event.Action = fmt.Sprintf("issue a certificate for “%s” as %s, valid for %s, signed by “%s”",
		truncateText(certificate.KeyTitle, maximumSecretNameCount), principals, validity, authority)
	event.CommandLine = describeCertificateRestrictions(certificate)
	event.Warning = fmt.Sprintf("This key can then sign in as %s on every server that trusts “%s”, until the certificate expires; it can't be taken back sooner.", principals, authority)
}

// describePrincipals lists at most 4 principals: "alper", "alper and deploy", "a, b, c, d and 2 more".
func describePrincipals(principals []string) string {
	shown := principals
	if len(shown) > 4 {
		shown = shown[:4]
	}
	truncated := make([]string, 0, len(shown))
	for _, principal := range shown {
		truncated = append(truncated, truncateText(principal, maximumSecretNameCount))
	}
	if more := len(principals) - len(shown); more > 0 {
		return strings.Join(truncated, ", ") + fmt.Sprintf(" and %d more", more)
	}
	if len(truncated) <= 1 {
		return strings.Join(truncated, "")
	}
	return strings.Join(truncated[:len(truncated)-1], ", ") + " and " + truncated[len(truncated)-1]
}

var certificateExtensionNames = map[string]string{
	sshcert.ExtensionPTY: "terminal", sshcert.ExtensionPortForwarding: "port forwarding", sshcert.ExtensionAgentForwarding: "agent forwarding",
	sshcert.ExtensionX11Forwarding: "X11 forwarding", sshcert.ExtensionUserRC: "~/.ssh/rc",
}

// describeCertificateRestrictions is the dialog's detail line: what the certificate allows, where from, and the one
// command it runs.
func describeCertificateRestrictions(certificate *clisocket.SSHCertificateDescription) string {
	allowed := []string{}
	for _, extension := range sshcert.ListExtensions() {
		if slices.Contains(certificate.Extensions, extension) {
			allowed = append(allowed, certificateExtensionNames[extension])
		}
	}
	parts := []string{"No terminal or forwarding"}
	if len(allowed) > 0 {
		parts = []string{"Allows " + strings.Join(allowed, ", ")}
	}
	if len(certificate.SourceAddresses) > 0 {
		parts = append(parts, "Only from "+strings.Join(certificate.SourceAddresses, ", "))
	}
	if certificate.ForceCommand != "" {
		parts = append(parts, "Runs only "+truncateText(certificate.ForceCommand, 80))
	}
	return strings.Join(parts, " · ")
}

func describeDays(days int) string {
	if days == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", days)
}

// listPhoneSecrets is the dialog's list of secrets as the phone shows it.
func listPhoneSecrets(event ApprovalEvent) []string {
	secrets := append([]string{}, event.SecretNames...)
	if event.MoreSecretCount > 0 {
		secrets = append(secrets, fmt.Sprintf("and %d more", event.MoreSecretCount))
	}
	return secrets
}

func (approver *Approver) buildCommandLinePhoneDescription(event ApprovalEvent) approval.Description {
	appName := event.ClientName
	if event.AppName != event.ClientName {
		appName = event.ClientName + " in " + describeInlineAppName(event)
	}
	description := approval.Description{
		Kind:         approval.KindCommandLine,
		AppName:      appName,
		AppIcon:      approver.getPhoneAppIcon(event),
		AppWarning:   strings.TrimSpace(event.AppWarning + " " + event.Warning),
		Allowance:    event.Allowance,
		Purpose:      "use Hisar",
		CommandLine:  event.ClientPath,
		TerminalName: event.TerminalName,
		Lifetime:     event.Lifetime,
	}
	if event.Action != "" {
		description.Purpose = event.Action
		description.CommandLine = event.CommandLine
		description.Secrets = listPhoneSecrets(event)
	}
	return description
}

func describeCommandLineClient(event ApprovalEvent) string {
	if event.AppName == event.ClientName {
		return fmt.Sprintf("%q", event.ClientName)
	}
	return fmt.Sprintf("%q in %s", event.ClientName, describeInlineAppName(event))
}

// ApproveCommandLine asks to let hisar use Hisar in what request.Coverage covers: a terminal session, an app, or one
// connection. When Hisar is locked, approving also unlocks it.
func (approver *Approver) ApproveCommandLine(ctx context.Context, request clisocket.ApprovalRequest) error {
	if approver.config.Emit == nil {
		return clisocket.ErrDenied
	}
	receivedAt := approver.config.Now()
	event := approver.buildCommandLineEvent(generateRequestID(), request)
	client := describeCommandLineClient(event)
	action := "use Hisar"
	if event.Action != "" {
		action = event.Action
	}
	return approver.waitForSocketApproval(ctx, &pendingApproval{
		event:           event,
		responseChannel: make(chan approvalResponse, 1),
		receivedAt:      receivedAt,
		approveReason:   fmt.Sprintf("allow %s to %s", client, action),
		unlockReason:    fmt.Sprintf("unlock Hisar for %s", client),
		phoneRequest:    approver.buildCommandLinePhoneDescription(event),
	})
}
