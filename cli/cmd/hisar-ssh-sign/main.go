// Command hisar-ssh-sign signs git commits and tags with an SSH key kept in Hisar. It is git's gpg.ssh.program: it takes
// the arguments of ssh-keygen -Y sign and has the Hisar app's SSH agent make the signature, on ~/.hisar/agent.sock
// (HISAR_SSH_AGENT_SOCKET) whatever SSH_AUTH_SOCK says, so signing needs no wrapper script and the approval dialog shows
// the commit. Every other ssh-keygen command, such as the -Y verify, -Y find-principals and -Y check-novalidate git runs to
// check signatures, goes to ssh-keygen unchanged.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const (
	programName            = "hisar-ssh-sign"
	agentSocketEnvironment = "HISAR_SSH_AGENT_SOCKET"
	// valueOptions are the ssh-keygen options that take a value, so that operands and -Y are found as its getopt finds them.
	valueOptions        = "CDEFIMNOPRVYZabfgmnrstwz"
	maximumKeyFileSize  = 64 << 10
	agentDialTimeout    = 2 * time.Second
	exitFailure         = 1
	standardStreamName  = "-"
	signatureFileSuffix = ".sig"
)

var (
	errAppNotRunning = errors.New("Hisar isn't running. Open the Hisar app and try again.")
	errSocketBlocked = errors.New("can't reach the Hisar app: a sandbox blocks its SSH agent socket. Sign outside the sandbox.")
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	options, operands, err := parseOptions(arguments)
	if err != nil || !isSignOperation(options) {
		return runSSHKeygen(arguments, stdin, stdout, stderr)
	}
	request, err := buildSignRequest(options, operands)
	if err == nil {
		err = sign(request, stdin, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", programName, err)
		return exitFailure
	}
	return 0
}

type option struct {
	letter byte
	value  string
}

// parseOptions splits arguments as ssh-keygen's getopt does: grouped flags, values attached or in the next argument,
// options up to the first operand or "--", then the operands.
func parseOptions(arguments []string) ([]option, []string, error) {
	var options []option
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		if argument == "--" {
			return options, arguments[index+1:], nil
		}
		if len(argument) < 2 || argument[0] != '-' {
			return options, arguments[index:], nil
		}
		for position := 1; position < len(argument); position++ {
			letter := argument[position]
			if !strings.ContainsRune(valueOptions, rune(letter)) {
				options = append(options, option{letter: letter})
				continue
			}
			value := argument[position+1:]
			if value == "" {
				index++
				if index == len(arguments) {
					return nil, nil, fmt.Errorf("option -%c needs a value", letter)
				}
				value = arguments[index]
			}
			options = append(options, option{letter: letter, value: value})
			break
		}
	}
	return options, nil, nil
}

func isSignOperation(options []option) bool {
	for _, option := range options {
		if option.letter == 'Y' {
			return option.value == "sign"
		}
	}
	return false
}

type signRequest struct {
	namespace     string
	keyPath       string
	hashAlgorithm string
	// messagePaths are the files to sign, each into <path>.sig; none, or "-", signs standard input to standard output.
	messagePaths []string
}

// buildSignRequest reads the options of ssh-keygen -Y sign: -n namespace, -f key, -O hashalg=, and -U, -q and -v, which
// change nothing here (the key is always in the agent, and nothing is printed but errors).
func buildSignRequest(options []option, operands []string) (signRequest, error) {
	request := signRequest{hashAlgorithm: defaultHashAlgorithm, messagePaths: operands}
	for _, option := range options {
		switch option.letter {
		case 'Y', 'U', 'q', 'v':
		case 'n':
			request.namespace = option.value
		case 'f':
			request.keyPath = option.value
		case 'O':
			hashAlgorithm, isHashAlgorithm := strings.CutPrefix(option.value, "hashalg=")
			if !isHashAlgorithm {
				return signRequest{}, fmt.Errorf("unsupported signing option -O %s", option.value)
			}
			if _, err := createHash(hashAlgorithm); err != nil {
				return signRequest{}, err
			}
			request.hashAlgorithm = hashAlgorithm
		default:
			return signRequest{}, fmt.Errorf("unsupported option -%c for -Y sign", option.letter)
		}
	}
	switch {
	case request.namespace == "":
		return signRequest{}, errors.New("missing the namespace (-n), such as -n git")
	case request.keyPath == "":
		return signRequest{}, errors.New("missing the public key (-f) of the SSH key in Hisar to sign with")
	}
	return request, nil
}

func sign(request signRequest, stdin io.Reader, stdout io.Writer) error {
	publicKey, err := loadPublicKey(request.keyPath)
	if err != nil {
		return err
	}
	connection, err := dialAgent()
	if err != nil {
		return err
	}
	defer connection.Close()
	signer := agentSigner{agent: agent.NewClient(connection), publicKey: publicKey}
	if len(request.messagePaths) == 0 || (len(request.messagePaths) == 1 && request.messagePaths[0] == standardStreamName) {
		armored, err := signer.signMessage(stdin, request.namespace, request.hashAlgorithm)
		if err != nil {
			return err
		}
		_, err = stdout.Write(armored)
		return err
	}
	for _, messagePath := range request.messagePaths {
		if err := signer.signFile(messagePath, request.namespace, request.hashAlgorithm); err != nil {
			return err
		}
	}
	return nil
}

// loadPublicKey reads the key git names in user.signingkey: a public key file, a literal key git wrote to a file for -U,
// or a private key file with its .pub beside it.
func loadPublicKey(path string) (ssh.PublicKey, error) {
	content, err := readKeyFile(path)
	if err != nil {
		return nil, fmt.Errorf("could not read the signing key: %w", err)
	}
	if publicKey, _, _, _, err := ssh.ParseAuthorizedKey(content); err == nil {
		return publicKey, nil
	}
	if content, err := readKeyFile(path + ".pub"); err == nil {
		if publicKey, _, _, _, err := ssh.ParseAuthorizedKey(content); err == nil {
			return publicKey, nil
		}
	}
	return nil, fmt.Errorf("%s is not an SSH public key. Set git's user.signingkey to the public key of an SSH key in Hisar (Copy public key on the key's page), or to a file holding it.", path)
}

func readKeyFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maximumKeyFileSize+1))
	if err == nil && len(content) > maximumKeyFileSize {
		return nil, fmt.Errorf("%s is too large for a key file", path)
	}
	return content, err
}

func getAgentSocketPath() (string, error) {
	if socketPath := os.Getenv(agentSocketEnvironment); socketPath != "" {
		return socketPath, nil
	}
	homeDirectory, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDirectory, ".hisar", "agent.sock"), nil
}

// dialAgent connects to the Hisar app's agent, never to SSH_AUTH_SOCK's: a signature from another agent would not be
// one Hisar approved.
func dialAgent() (net.Conn, error) {
	socketPath, err := getAgentSocketPath()
	if err != nil {
		return nil, err
	}
	connection, err := net.DialTimeout("unix", socketPath, agentDialTimeout)
	switch {
	case err == nil:
		return connection, nil
	case errors.Is(err, fs.ErrPermission):
		return nil, errSocketBlocked
	}
	return nil, errAppNotRunning
}

type agentSigner struct {
	agent     agent.ExtendedAgent
	publicKey ssh.PublicKey
}

// signFile writes the signature of path to path.sig; like ssh-keygen without a terminal to ask, it never overwrites one.
func (signer agentSigner) signFile(path, namespace, hashAlgorithm string) error {
	message, err := os.Open(path)
	if err != nil {
		return err
	}
	armored, err := signer.signMessage(message, namespace, hashAlgorithm)
	message.Close()
	if err != nil {
		return err
	}
	signaturePath := path + signatureFileSuffix
	signatureFile, err := os.OpenFile(signaturePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists", signaturePath)
		}
		return err
	}
	if _, err := signatureFile.Write(armored); err != nil {
		signatureFile.Close()
		os.Remove(signaturePath)
		return err
	}
	return signatureFile.Close()
}

func (signer agentSigner) signMessage(message io.Reader, namespace, hashAlgorithm string) ([]byte, error) {
	messageHash, err := hashMessage(message, hashAlgorithm)
	if err != nil {
		return nil, err
	}
	signedData := buildSignedData(namespace, hashAlgorithm, messageHash)
	// A certificate's own key signs, and the signature carries the certificate, as ssh-keygen's does.
	agentKey := signer.publicKey
	if certificate, isCertificate := agentKey.(*ssh.Certificate); isCertificate {
		agentKey = certificate.Key
	}
	var flags agent.SignatureFlags
	if agentKey.Type() == ssh.KeyAlgoRSA {
		flags = agent.SignatureFlagRsaSha512
	}
	signature, err := signer.agent.SignWithFlags(agentKey, signedData, flags)
	if err != nil {
		return nil, fmt.Errorf("Hisar did not sign with %s: the request was denied or timed out, or the key is not in a vault Hisar is unlocked for", ssh.FingerprintSHA256(agentKey))
	}
	// ssh-keygen refuses RSA signatures with SHA-1, and a signature that does not verify is no use to git.
	if signature.Format == ssh.KeyAlgoRSA || agentKey.Verify(signedData, signature) != nil {
		return nil, errors.New("Hisar returned a signature that does not verify")
	}
	return armorSignature(buildSignatureBlob(signer.publicKey, namespace, hashAlgorithm, signature)), nil
}

// runSSHKeygen hands any command but -Y sign to ssh-keygen, with the same arguments, streams and exit code.
func runSSHKeygen(arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	keygenPath, err := findSSHKeygen()
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", programName, err)
		return exitFailure
	}
	command := exec.Command(keygenPath, arguments...)
	command.Stdin, command.Stdout, command.Stderr = stdin, stdout, stderr
	if err := command.Run(); err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() > 0 {
			return exitError.ExitCode()
		}
		fmt.Fprintf(stderr, "%s: running ssh-keygen: %v\n", programName, err)
		return exitFailure
	}
	return 0
}

// findSSHKeygen finds ssh-keygen on PATH, refusing this program under that name, which would run itself forever.
func findSSHKeygen() (string, error) {
	keygenPath, err := exec.LookPath("ssh-keygen")
	if err != nil {
		return "", errors.New("signs only (-Y sign); everything else goes to ssh-keygen, which is not on PATH")
	}
	if executablePath, err := os.Executable(); err == nil && isSameFile(keygenPath, executablePath) {
		return "", fmt.Errorf("%s is %s itself, not OpenSSH's ssh-keygen", keygenPath, programName)
	}
	return keygenPath, nil
}

func isSameFile(path, otherPath string) bool {
	fileInfo, err := os.Stat(path)
	otherFileInfo, otherErr := os.Stat(otherPath)
	return err == nil && otherErr == nil && os.SameFile(fileInfo, otherFileInfo)
}
