package clisocket

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/tryhisar/hisar/core/agentharness"
	"github.com/tryhisar/hisar/core/cliprotocol"
)

const DefaultApprovalLifetime = 10 * time.Minute

var ErrDenied = errors.New("Hisar denied the request (it was declined)")

// TimeoutError is a request nobody answered before the dialog's deadline, 1 minute or 2 when a phone can answer.
type TimeoutError struct {
	Timeout time.Duration
}

func (err TimeoutError) Error() string {
	minuteCount := int((err.Timeout + 30*time.Second) / time.Minute)
	if minuteCount <= 1 {
		return "Hisar denied the request (it was not answered within a minute)"
	}
	return fmt.Sprintf("Hisar denied the request (it was not answered within %d minutes)", minuteCount)
}

func (TimeoutError) Is(target error) bool { return target == ErrDenied }

// convertDenial answers a refused approval (ErrDenied or a TimeoutError) with the denied code and its reason.
func convertDenial(err error) error {
	if errors.Is(err, ErrDenied) {
		return cliprotocol.NewError(cliprotocol.ErrorDenied, err.Error())
	}
	return err
}

// ApprovalRequest is what the approval window shows about a command-line caller; a secrets.resolve request also
// names its secrets and, for hisar run, the command it starts. A share link request names its item and fields.
type ApprovalRequest struct {
	ClientPID    int
	ClientPath   string
	ParentPID    int
	TerminalName string
	// Coverage says what approving covers: the terminal session, the app (callers without a terminal), or this connection.
	Coverage        ApprovalCoverage
	IsSecretRequest bool
	SecretNames     []string
	CommandLine     []string
	ShareLink       *ShareLinkDescription
	Export          *ExportDescription
	ServiceAccount  *ServiceAccountDescription
	SSHCertificate  *SSHCertificateDescription
}

// SSHCertificateDescription is a certificate about to be signed with a certificate authority (docs/docs/security/ssh-agent.md#ssh-certificates), as it will be
// signed: for a user certificate the key, principals, validity and restrictions; for a host certificate the host names
// and the host key's fingerprint.
type SSHCertificateDescription struct {
	IsHost          bool
	AuthorityTitle  string
	KeyTitle        string
	HostFingerprint string
	Principals      []string
	Validity        time.Duration
	Extensions      []string
	ForceCommand    string
	SourceAddresses []string
}

// ServiceAccountDescription is a service account being created, or given a vault (docs/docs/security/service-accounts.md): what its token will read
// without the user. LifetimeDays is set for a creation; VaultName for a grant. IsApprovalRequired says whether its
// sign-ins wait for the user.
type ServiceAccountDescription struct {
	IsCreating         bool
	Name               string
	VaultName          string
	LifetimeDays       int
	IsApprovalRequired bool
}

// ExportDescription is an export of every vault to Path; IsPlain means the file is not encrypted.
type ExportDescription struct {
	IsPlain bool
	Path    string
}

type ShareLinkDescription struct {
	Title       string
	FieldLabels []string
	Detail      string
}

// Approver asks the user; it returns nil when approved and ErrDenied otherwise.
type Approver interface {
	ApproveCommandLine(ctx context.Context, request ApprovalRequest) error
}

type pendingApproval struct {
	done chan struct{}
	err  error
}

// scopeApprovals is one memory of approved scopes: when each was last used, and the dialog open for each.
type scopeApprovals struct {
	// idleLifetime ends an approval that long after its last request; 0 keeps it until ClearAll or RevokeLauncher.
	idleLifetime    time.Duration
	lastUsedByScope map[approvalScope]time.Time
	pendingByScope  map[approvalScope]*pendingApproval
}

func newScopeApprovals(idleLifetime time.Duration) scopeApprovals {
	return scopeApprovals{idleLifetime: idleLifetime, lastUsedByScope: map[approvalScope]time.Time{}, pendingByScope: map[approvalScope]*pendingApproval{}}
}

// SessionApprovals remembers what the user approved on cli.sock. The command line and launchers have separate memories,
// so approving one never approves the other, even for the same app; agents keep their own state per live agent
// session, or per connection outside a harness. One mutex and one generation cover all of it, so ClearAll (lock,
// sign-out, switch off) ends everything, a dialog still open too.
type SessionApprovals struct {
	mutex    sync.Mutex
	lifetime time.Duration
	now      func() time.Time
	// commandLine approvals end lifetime after their scope's last request.
	commandLine scopeApprovals
	// launchers last until Hisar locks, the switch goes off, or Settings revokes them; their scope is always an app.
	launchers     scopeApprovals
	agentsByScope map[approvalScope]*agentState
	// agentSessions are the live agent sessions both sockets share; an agent session's grants end with it.
	agentSessions         *agentharness.Sessions
	onAgentSessionsChange func()
	// agentGrants keeps what recognized harnesses may use without asking, across their sessions; ClearAll keeps them.
	agentGrants AgentGrantStore
	// agentHosts are the apps revokeApp ended, until ForgetAgentHost; an app approval for one of them is never recorded
	// again, and a dialog answered after revokeApp is denied. ClearAll keeps them: they are no approval.
	agentHosts map[AppIdentity]bool
	// accountID is the account Hisar has open (SetAccount); generation changes with it, so no generation spans two.
	accountID  string
	generation int
}

// NewSessionApprovals keeps approvals for lifetime after their scope's last request. agentSessions are the live agent
// sessions the SSH agent shares; nil keeps sessions of these approvals' own, for Hisar without an SSH agent.
func NewSessionApprovals(lifetime time.Duration, now func() time.Time, agentSessions *agentharness.Sessions) *SessionApprovals {
	if lifetime == 0 {
		lifetime = DefaultApprovalLifetime
	}
	if now == nil {
		now = time.Now
	}
	if agentSessions == nil {
		agentSessions = agentharness.NewSessions(now)
	}
	approvals := &SessionApprovals{
		lifetime:      lifetime,
		now:           now,
		commandLine:   newScopeApprovals(lifetime),
		launchers:     newScopeApprovals(0),
		agentsByScope: map[approvalScope]*agentState{},
		agentSessions: agentSessions,
		agentHosts:    map[AppIdentity]bool{},
		agentGrants:   &memoryAgentGrants{},
	}
	agentSessions.Watch(approvals.followAgentSession)
	return approvals
}

// revokeAppPath needs approvals.mutex.
func (memory *scopeApprovals) revokeAppPath(appPath string) {
	for scope := range memory.lastUsedByScope {
		if scope.app.Path == appPath {
			delete(memory.lastUsedByScope, scope)
		}
	}
}

// isCurrent needs approvals.mutex; it drops an approval whose idle lifetime passed.
func (approvals *SessionApprovals) isCurrent(memory *scopeApprovals, scope approvalScope) bool {
	lastUsedAt, isFound := memory.lastUsedByScope[scope]
	if !isFound {
		return false
	}
	if memory.idleLifetime > 0 && approvals.now().Sub(lastUsedAt) >= memory.idleLifetime {
		delete(memory.lastUsedByScope, scope)
		return false
	}
	return true
}

func (approvals *SessionApprovals) isApproved(memory *scopeApprovals, scope approvalScope) bool {
	approvals.mutex.Lock()
	defer approvals.mutex.Unlock()
	return approvals.isCurrent(memory, scope)
}

// require refreshes a current approval, or runs ask once for the scope while concurrent requests for it wait; the
// request is denied if ClearAll ran while the dialog was open, or if its app became an agent host.
func (approvals *SessionApprovals) require(memory *scopeApprovals, scope approvalScope, ask func() error) error {
	approvals.mutex.Lock()
	if approvals.isCurrent(memory, scope) {
		memory.lastUsedByScope[scope] = approvals.now()
		approvals.mutex.Unlock()
		return nil
	}
	if pending, isPending := memory.pendingByScope[scope]; isPending {
		approvals.mutex.Unlock()
		<-pending.done
		if pending.err != nil {
			return pending.err
		}
		return approvals.require(memory, scope, ask)
	}
	pending := &pendingApproval{done: make(chan struct{})}
	memory.pendingByScope[scope] = pending
	generation := approvals.generation
	approvals.mutex.Unlock()

	pending.err = ask()

	approvals.mutex.Lock()
	delete(memory.pendingByScope, scope)
	if approvals.isOutdated(scope, generation) {
		pending.err = ErrDenied
	} else if pending.err == nil {
		memory.lastUsedByScope[scope] = approvals.now()
	}
	approvals.mutex.Unlock()
	close(pending.done)
	return pending.err
}

// requireAlways asks even when the scope is approved; a nil memory approves only this request.
func (approvals *SessionApprovals) requireAlways(memory *scopeApprovals, scope approvalScope, ask func() error) error {
	approvals.mutex.Lock()
	generation := approvals.generation
	approvals.mutex.Unlock()
	err := ask()
	approvals.mutex.Lock()
	defer approvals.mutex.Unlock()
	if approvals.isOutdated(scope, generation) {
		return ErrDenied
	}
	if err == nil && memory != nil {
		memory.lastUsedByScope[scope] = approvals.now()
	}
	return err
}

// isOutdated needs approvals.mutex: ClearAll ran since generation, or the scope's app became an agent host.
func (approvals *SessionApprovals) isOutdated(scope approvalScope, generation int) bool {
	return generation != approvals.generation || approvals.agentHosts[scope.app]
}

// ClearAll ends every approval, launchers' too, e.g. when Hisar locks; an approval in progress is denied too. What
// agents remember stays for their sessions and connections, and the grants of recognized harnesses stay in the store:
// signing out (SetAccount) ends them.
func (approvals *SessionApprovals) ClearAll() {
	approvals.mutex.Lock()
	clear(approvals.commandLine.lastUsedByScope)
	clear(approvals.launchers.lastUsedByScope)
	for _, agent := range approvals.agentsByScope {
		agent.isApproved = false
	}
	approvals.generation++
	approvals.mutex.Unlock()
	approvals.notifyAgentSessions()
}

// SetAccount tells the approvals which account Hisar has, "" once it signs out. Another account ends every approval
// and every grant kept outside the store, like ClearAll, and so does signing out.
func (approvals *SessionApprovals) SetAccount(accountID string) {
	approvals.mutex.Lock()
	if accountID == approvals.accountID {
		approvals.mutex.Unlock()
		return
	}
	approvals.accountID = accountID
	clear(approvals.commandLine.lastUsedByScope)
	clear(approvals.launchers.lastUsedByScope)
	clear(approvals.agentsByScope)
	approvals.generation++
	approvals.mutex.Unlock()
	approvals.notifyAgentSessions()
}

// revokeApp ends the command-line and launcher approvals of the app's path once the app hosted an agent session, and
// denies the ones whose dialog is still open.
func (approvals *SessionApprovals) revokeApp(app AppIdentity) {
	approvals.mutex.Lock()
	defer approvals.mutex.Unlock()
	approvals.commandLine.revokeAppPath(app.Path)
	approvals.launchers.revokeAppPath(app.Path)
	approvals.agentHosts[app] = true
}

// ForgetAgentHost lets the app's approvals be recorded again, once Settings forgot that the app hosted an agent session.
func (approvals *SessionApprovals) ForgetAgentHost(app AppIdentity) {
	approvals.mutex.Lock()
	defer approvals.mutex.Unlock()
	delete(approvals.agentHosts, app)
}

// forgetConnection drops what only the closed connection could use: the agent state of a connection outside a harness
// and its connection-scoped approval (only the command line has those). An agent session's state outlives it.
func (approvals *SessionApprovals) forgetConnection(connectionID uint64) {
	approvals.mutex.Lock()
	defer approvals.mutex.Unlock()
	delete(approvals.commandLine.lastUsedByScope, approvalScope{connectionID: connectionID})
	delete(approvals.agentsByScope, approvalScope{connectionID: connectionID})
}
