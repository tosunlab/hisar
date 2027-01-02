// Package agent runs the Hisar SSH agent inside the desktop app: approvals, the socket and ~/.ssh/config.
//
// The Approver asks the user about SSH, command-line, coding-agent and launcher requests in one queue: approver.go
// holds its types, approver_ssh.go, approver_commandline.go, approver_agent.go and approver_launcher.go build each kind
// of dialog, approver_waiting.go waits for the answer and approver_respond.go takes it from the window or the phone.
package agent

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/desktop/appinfo"
)

const (
	ApprovalEventName           = "ssh-approval"
	ApprovalClosedEventName     = "ssh-approval-closed"
	ApprovalFailedEventName     = "ssh-approval-failed"
	defaultApprovalTimeout      = 60 * time.Second
	defaultPhoneApprovalTimeout = 2 * time.Minute
	touchIDCancelAttemptCount   = 20
	touchIDCancelInterval       = 250 * time.Millisecond
	ApprovalKindSSHKey          = "ssh-key"
	ApprovalKindCommandLine     = "command-line"
	commandLineClientName       = "hisar"
)

var (
	errTouchIDFailed    = errors.New(describeBiometricFailure(runtime.GOOS))
	errPasswordRequired = errors.New("Enter your master password to unlock Hisar.")
	// errPresenceRequired refuses a bare Approve for an agent on a Mac without Touch ID: a computer-use agent can click it.
	errPresenceRequired = errors.New("Enter your master password to approve.")
	// errSecurityKeyRequired refuses a bare Approve when Settings chose the security key: a click never approves then.
	errSecurityKeyRequired = errors.New("Touch your security key, or use your master password to approve.")
	// errSecurityKeyNotOffered refuses a security key answer for a request the dialog did not offer it for (passkeys).
	errSecurityKeyNotOffered = errors.New("This request cannot be approved with a security key.")
	// errSecurityKeyCheckEnded ends a security key check whose request was answered, denied or expired meanwhile.
	errSecurityKeyCheckEnded = errors.New("This request has ended.")
	errPasswordCheck         = errors.New("Hisar cannot check the master password here.")
	// Locking closes the session a passkey ceremony belongs to, so its approval cannot unlock Hisar instead.
	errPasskeyCeremonyEnded = errors.New("Hisar locked, so this passkey request has ended. Try again in your browser.")
)

// describeBiometricFailure is the failed check as the approval window shows it: Touch ID on the Mac, fprintd's
// fingerprint check on Linux.
func describeBiometricFailure(system string) string {
	if system == "linux" {
		return "Fingerprint check did not confirm it's you. Try again, or deny."
	}
	return "Touch ID did not confirm it's you. Try again, or deny."
}

type Biometric interface {
	IsAvailable() bool
	Authenticate(reason string) error
}

// Unlocker lets the approval window unlock a locked Hisar, or check the master password when it is unlocked.
// ConfirmWithTouchID runs the Touch ID check of an unlocked Hisar after any Touch ID unlock or setup of Hisar's own, so
// the check cannot take the key read that unlock prepared for its prompt.
type Unlocker interface {
	IsLocked() bool
	IsTouchIDUnlockReady() bool
	UnlockWithTouchID(authenticate func(reason string) error) error
	ConfirmWithTouchID(authenticate func() error) error
	UnlockWithPassword(password string) error
	VerifyPassword(password string) error
}

// The approval methods of Settings → Security, as app.ApprovalPreference stores them.
const (
	ApprovalMethodSecurityKey = "security-key"
	ApprovalMethodEither      = "either"
)

// SecurityKeyConfirmer confirms approvals with a security key touch (docs/docs/security/accounts.md#approving-with-a-security-key): GetApprovalMethod is the Settings
// choice in effect ("" for Touch ID, the fingerprint or the dialog), IsSecurityKeyApprovalReady whether an added key can
// approve now (while locked, only when the same touch can unlock). ConfirmWithSecurityKey asks a connected key to sign
// the approval of requestID described as description, verifies it, and unlocks a locked Hisar with the same touch;
// errors with a GetSecurityKeyReason method say what the dialog does next. CancelSecurityKey ends a check that waits.
type SecurityKeyConfirmer interface {
	GetApprovalMethod() string
	IsSecurityKeyApprovalReady() bool
	ConfirmWithSecurityKey(requestID, description, pin string) error
	CancelSecurityKey()
}

// The reasons a security key check failed, as app.SecurityKeyApprovalError gives them and the dialog reads them.
const (
	SecurityKeyReasonPIN       = "pin"
	SecurityKeyReasonMissing   = "missing"
	SecurityKeyReasonCancelled = "cancelled"
)

// getSecurityKeyReason reads the reason of a failed security key check.
func getSecurityKeyReason(err error) string {
	var reasoned interface{ GetSecurityKeyReason() string }
	if errors.As(err, &reasoned) {
		return reasoned.GetSecurityKeyReason()
	}
	return ""
}

// PhoneApprover sends an open dialog to the account's phones; decide gets a verified answer at most once,
// and finish withdraws the request when the dialog closes. StartPhoneApproval sends nothing when it fails, with
// approval.ErrSealedTooLarge for a request too long for a phone.
type PhoneApprover interface {
	IsPhoneApprovalAvailable() bool
	StartPhoneApproval(description approval.Description, expiresAt time.Time, posted func(isSent bool), decide func(answer approval.AcceptedAnswer)) (finish func(), err error)
}

// ApprovalEvent is what the approval window shows; AppName and AppIconURL describe the app responsible for the request,
// or for another RequesterKind what stands in for one ("A background process"), with the programs in between in ChainProcesses.
// Command-line requests have Kind ApprovalKindCommandLine and no key; either kind unlocks Hisar when IsUnlockRequired.
type ApprovalEvent struct {
	RequestID              string         `json:"requestID"`
	Kind                   string         `json:"kind"`
	RequesterKind          string         `json:"requesterKind"`
	AppName                string         `json:"appName"`
	AppIconURL             string         `json:"appIconURL"`
	AppPath                string         `json:"appPath"`
	AppSignature           string         `json:"appSignature"`
	AppSigner              string         `json:"appSigner"`
	AppWarning             string         `json:"appWarning"`
	ChainProcesses         []ChainProcess `json:"allChainProcess"`
	ClientName             string         `json:"clientName"`
	ClientPath             string         `json:"clientPath"`
	KeyTitle               string         `json:"keyTitle"`
	Fingerprint            string         `json:"fingerprint"`
	DestinationHost        string         `json:"destinationHost"`
	DestinationFingerprint string         `json:"destinationFingerprint"`
	IsForwarded            bool           `json:"isForwarded"`
	ForwardedFromHost      string         `json:"forwardedFromHost"`
	Purpose                string         `json:"purpose"`
	Action                 string         `json:"action"`
	Target                 string         `json:"target"`
	CommandLine            string         `json:"commandLine"`
	RepositoryPath         string         `json:"repositoryPath"`
	HostAndPort            string         `json:"hostAndPort"`
	Branch                 string         `json:"branch"`
	CommitSubject          string         `json:"commitSubject"`
	IsRememberable         bool           `json:"isRememberable"`
	IsCompact              bool           `json:"isCompact"`
	IsTouchIDApproval      bool           `json:"isTouchIDApproval"`
	// IsSecurityKeyApproval: the dialog asks a security key as soon as it shows the request (Settings chose Security
	// key, or Either without Touch ID); IsSecurityKeyOffered: it offers the security key at all.
	IsSecurityKeyApproval bool `json:"isSecurityKeyApproval"`
	IsSecurityKeyOffered  bool `json:"isSecurityKeyOffered"`
	// IsSecurityKeySSHKey: the request is for a security key SSH key, which the key must sign after the approval, and
	// IsSecurityKeyPINRequired that it asks for its PIN too (docs/docs/security/ssh-agent.md#security-key-ssh-keys). A notice of Kind ApprovalKindSecurityKeySSH
	// then shows SecurityKeyStep: "pin" asks for the key's PIN, "touch" to touch the key, "connect" to plug it in.
	IsSecurityKeySSHKey      bool   `json:"isSecurityKeySSHKey,omitempty"`
	IsSecurityKeyPINRequired bool   `json:"isSecurityKeyPINRequired,omitempty"`
	SecurityKeyStep          string `json:"securityKeyStep,omitempty"`
	TimeoutAt                string `json:"timeoutAt"`
	TimeoutMilliseconds      int64  `json:"timeoutMilliseconds"`
	TerminalName             string `json:"terminalName"`
	// Coverage is what approving a command-line or launcher request covers: clisocket's terminal-session, app or
	// connection. Allowance is what approving it lets the requester do, which the dialog and the phones show after
	// "Allows". Lifetime is how long a command-line approval of it lasts, "until 10 minutes after …", which they show
	// after "Lasts".
	Coverage           string `json:"coverage"`
	Allowance          string `json:"allowance,omitempty"`
	Lifetime           string `json:"lifetime"`
	IsUnlockRequired   bool   `json:"isUnlockRequired"`
	IsPasswordUnlock   bool   `json:"isPasswordUnlock"`
	IsPhoneApproval    bool   `json:"isPhoneApproval"`
	PhoneApprovalState string `json:"phoneApprovalState"`
	// IsTooLongForPhone is set instead of IsPhoneApproval when a phone could answer but the request is too long to send.
	IsTooLongForPhone bool `json:"isTooLongForPhone"`
	// SecretNames lists the first secrets of a secrets.resolve request; MoreSecretCount counts the rest.
	SecretNames     []string `json:"allSecretName"`
	MoreSecretCount int      `json:"moreSecretCount"`
	// Agent requests (Kind ApprovalKindAgent) name the agent; Purpose is connect, run, code or reveal. A launcher's share
	// link request has Purpose share-link.
	AgentName string `json:"agentName"`
	// HarnessName is the agent harness the request comes from inside, such as omp, and AgentNameSource says how Hisar
	// knows AgentName (AgentNameSignature, AgentNameProcess or AgentNameGiven). ProjectName is the folder the harness
	// works in, the last part of ProjectPath.
	HarnessName              string `json:"harnessName"`
	AgentNameSource          string `json:"agentNameSource"`
	HarnessProgramPath       string `json:"harnessProgramPath"`
	HarnessProgramEntrypoint string `json:"harnessProgramEntrypoint"`
	ProjectName              string `json:"projectName"`
	ProjectPath              string `json:"projectPath"`
	WorkingDirectory         string `json:"workingDirectory"`
	RememberLabel            string `json:"rememberLabel"`
	IsRememberedByDefault    bool   `json:"isRememberedByDefault"`
	// RememberPeriod says how long a remembered SSH approval lasts, as the checkbox ends: "for 1 hour" or "until Hisar locks".
	RememberPeriod       string `json:"rememberPeriod"`
	IsConnectionApproval bool   `json:"isConnectionApproval"`
	Warning              string `json:"warning"`
	// RequiresPresence: Approve alone never approves, since an agent that controls the screen could click it; Touch ID,
	// the master password or the phone does. Every agent request requires it.
	RequiresPresence bool `json:"requiresPresence"`
	// GrantDurations are how long the user may let the agent keep what it asks for (clisocket.AgentGrantDuration),
	// "once" first, and GrantDuration the one chosen; none for a connection. GrantScope says what a longer choice
	// covers: exactly what the request names, such as the one field a reveal reads.
	GrantDurations   []string `json:"allGrantDuration"`
	GrantDuration    string   `json:"grantDuration"`
	GrantScope       string   `json:"grantScope"`
	GrantHolderScope string   `json:"grantHolderScope"`
	// Website and BrowserName are where an agent sign-in goes, as Hisar observed it; Logins are the logins saved for
	// Website, and LoginIndex the one chosen.
	Website     string          `json:"website"`
	BrowserName string          `json:"browserName"`
	Logins      []ApprovalLogin `json:"allLogin"`
	LoginIndex  int             `json:"loginIndex"`
}

// ApprovalLogin is a login an agent sign-in may use, as the dialog lists it.
type ApprovalLogin struct {
	VaultName string `json:"vaultName"`
	Title     string `json:"title"`
	Username  string `json:"username"`
}

type ApprovalFailedEvent struct {
	RequestID string `json:"requestID"`
	Message   string `json:"message"`
	// SecurityKeyReason is set when a security key check failed: SecurityKeyReasonPIN asks for the key's PIN,
	// SecurityKeyReasonMissing falls back to Touch ID or the master password.
	SecurityKeyReason string `json:"securityKeyReason,omitempty"`
}

type ApproverConfig struct {
	Biometric Biometric
	// Emit sends a UI event: ApprovalEventName with an ApprovalEvent, ApprovalClosedEventName with the request ID,
	// ApprovalFailedEventName with an ApprovalFailedEvent.
	Emit func(eventName string, data any)
	// ShowApprovalWindow shows the window for the request it is answering first, compact or full.
	ShowApprovalWindow func(isCompact bool)
	HideApprovalWindow func()
	// CancelBiometric ends a Touch ID check in progress, so Deny does not wait for the sensor.
	CancelBiometric func()
	// ResolveRequester finds the app responsible for a process and reads its process chain; nil shows only the program.
	ResolveRequester func(pid int) appinfo.Requester
	// ReturnToApp brings a launcher's app forward again once its approval was answered: the approval window took the
	// focus, and a launcher such as Raycast hides its window when it loses it. nil leaves the focus where it is.
	ReturnToApp func(bundlePath string)
	// GetAppIconPNG renders an app's icon for the phone; nil sends the app's name only.
	GetAppIconPNG func(bundlePath string, size int) ([]byte, error)
	ReadFile      FileReader
	HomeDirectory string
	// IsCompactApproval is the Settings switch for the compact layout.
	IsCompactApproval func() bool
	Unlocker          Unlocker
	// SecurityKey confirms approvals with a security key when Settings asks for it; nil offers none.
	SecurityKey SecurityKeyConfirmer
	// PhoneApprover lets the account's phones answer while Hisar is unlocked; nil keeps approvals on this Mac.
	PhoneApprover PhoneApprover
	Timeout       time.Duration
	// PhoneApprovalTimeout is how long a dialog that the phone can answer waits, so there is time to reach for the phone.
	PhoneApprovalTimeout time.Duration
	// GetSigningRememberDuration is the Settings choice for remembering commit signatures; 0 always asks.
	GetSigningRememberDuration func() time.Duration
	// GetSSHRememberDuration is the Settings choice for how long a remembered SSH approval lasts; 0 means until Hisar locks,
	// nil the agent's default.
	GetSSHRememberDuration func() time.Duration
	Now                    func() time.Time
}

type approvalResponse struct {
	isAuthorized bool
	password     string
	// isSecurityKey asks the security key (with pin, the key's PIN once it asked for one) instead of Touch ID.
	isSecurityKey bool
	pin           string
}

type pendingApproval struct {
	receivedAt      time.Time
	event           ApprovalEvent
	responseChannel chan approvalResponse
	phoneChannel    chan approval.AcceptedAnswer
	phoneRequest    approval.Description
	timedOutAfter   time.Duration
	approveReason   string
	unlockReason    string
	// describeChoice, for an agent request, builds the Touch ID reasons from the choice they approve: approveReason and
	// unlockReason then go unused.
	describeChoice func(choice agentChoice) (approveReason, unlockReason string)
	// isMacOnly keeps the request off the phone, which cannot choose among logins.
	isMacOnly bool
	// isRemembered, choice, approvedChoice, isAuthenticating, isTouchIDCancelled, isDenied and isFinished are guarded by
	// Approver.mutex. approvedChoice is the choice the user's presence approved. isDenied: a Deny was accepted, which is
	// final, so no Touch ID check, password or phone answer that ends after it approves the request.
	isRemembered       bool
	choice             agentChoice
	approvedChoice     agentChoice
	isAuthenticating   bool
	isTouchIDCancelled bool
	// isSecurityKeyWaiting and isSecurityKeyCancelled, guarded by Approver.mutex, are the security key check's.
	isSecurityKeyWaiting   bool
	isSecurityKeyCancelled bool
	isDenied               bool
	isFinished             bool
}

// Approver shows the approval window for each request; approving then asks for Touch ID when the Mac has it.
type Approver struct {
	config         ApproverConfig
	biometricMutex sync.Mutex
	// securityKeyMutex keeps one security key check at a time, like biometricMutex for Touch ID.
	securityKeyMutex sync.Mutex
	// authorizing counts authorize goroutines, which may outlive their request while another Touch ID check holds biometricMutex.
	authorizing     sync.WaitGroup
	mutex           sync.Mutex
	pendingRequests []*pendingApproval
	openNotices     int
	presenter       presenter
	// signing is guarded by mutex.
	signing rememberedSigning
}

func NewApprover(config ApproverConfig) *Approver {
	if config.Timeout == 0 {
		config.Timeout = defaultApprovalTimeout
	}
	if config.PhoneApprovalTimeout == 0 {
		config.PhoneApprovalTimeout = defaultPhoneApprovalTimeout
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	if config.ReadFile == nil {
		config.ReadFile = ReadSmallRegularFile
	}
	approver := &Approver{config: config}
	approver.presenter.idle.L = &approver.presenter.mutex
	return approver
}

func (approver *Approver) emit(eventName string, data any) {
	approver.presenter.present(func() { approver.config.Emit(eventName, data) })
}

func (approver *Approver) IsTouchIDApproval() bool {
	return approver.config.Biometric != nil && approver.config.Biometric.IsAvailable()
}

func generateRequestID() string {
	randomBytes := make([]byte, 16)
	rand.Read(randomBytes)
	return hex.EncodeToString(randomBytes)
}

func (approver *Approver) isLocked() bool {
	return approver.config.Unlocker != nil && approver.config.Unlocker.IsLocked()
}

// setUnlockState sets how the dialog confirms the request: the security key per Settings, and whether it unlocks Hisar
// first, with Touch ID, the security key or the master password.
func (approver *Approver) setUnlockState(event *ApprovalEvent) {
	approver.setSecurityKeyState(event)
	if !approver.isLocked() {
		return
	}
	event.IsUnlockRequired = true
	isTouchIDReady := event.IsTouchIDApproval && approver.config.Unlocker.IsTouchIDUnlockReady()
	event.IsPasswordUnlock = !isTouchIDReady && !event.IsSecurityKeyOffered
	if event.IsSecurityKeyOffered && !isTouchIDReady {
		event.IsSecurityKeyApproval = true
	}
}

// setSecurityKeyState offers the security key when Settings chose it and a key can approve now. Passkeys never take it:
// their user verification must verify the person, which a touch alone does not.
func (approver *Approver) setSecurityKeyState(event *ApprovalEvent) {
	confirmer := approver.config.SecurityKey
	if confirmer == nil || event.Kind == ApprovalKindPasskey {
		return
	}
	method := confirmer.GetApprovalMethod()
	if (method != ApprovalMethodSecurityKey && method != ApprovalMethodEither) || !confirmer.IsSecurityKeyApprovalReady() {
		return
	}
	event.IsSecurityKeyOffered = true
	event.IsSecurityKeyApproval = method == ApprovalMethodSecurityKey || !event.IsTouchIDApproval
}
