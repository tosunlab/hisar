package securitykey

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// CTAPHID (CTAP 2.1 §11.2): messages over 64-byte HID reports on a channel the authenticator allocates.
const (
	reportSize            = 64
	initPayloadSize       = reportSize - 7
	continuationSize      = reportSize - 5
	broadcastChannel      = 0xffffffff
	commandPing           = 0x81
	commandInit           = 0x86
	commandCBOR           = 0x90
	commandCancel         = 0x91
	commandKeepalive      = 0xbb
	commandError          = 0xbf
	keepaliveUserPresence = 2
	maxMessageSize        = initPayloadSize + 128*continuationSize
	// readInterval bounds one read, so a cancelled ceremony is noticed soon.
	readInterval = 100 * time.Millisecond
)

var errReadTimeout = errors.New("securitykey: read timed out")

// device is one FIDO HID interface: whole 64-byte reports, without a report ID.
type device interface {
	// WriteReport sends one output report.
	WriteReport(report []byte) error
	// ReadReport waits at most timeout for an input report; errReadTimeout when none came.
	ReadReport(timeout time.Duration) ([]byte, error)
	Close() error
}

// channel is a CTAPHID channel on a device.
type channel struct {
	device device
	id     uint32
	// onUserPresenceNeeded runs once per message when the key waits for a touch.
	onUserPresenceNeeded func()
}

func openChannel(device device) (*channel, error) {
	nonce := make([]byte, 8)
	rand.Read(nonce)
	broadcast := &channel{device: device, id: broadcastChannel}
	if err := broadcast.send(commandInit, nonce); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		command, payload, err := broadcast.receive(context.Background(), time.Until(deadline))
		if err != nil {
			return nil, err
		}
		// Another program's INIT answer, or an answer to an earlier one, has another nonce.
		if command != commandInit || len(payload) < 17 || string(payload[:8]) != string(nonce) {
			continue
		}
		return &channel{device: device, id: binary.BigEndian.Uint32(payload[8:12])}, nil
	}
	return nil, errors.New("securitykey: the security key did not answer")
}

func (c *channel) send(command byte, payload []byte) error {
	if len(payload) > maxMessageSize {
		return errors.New("securitykey: message too long")
	}
	report := make([]byte, reportSize)
	binary.BigEndian.PutUint32(report, c.id)
	report[4] = command
	binary.BigEndian.PutUint16(report[5:], uint16(len(payload)))
	sent := copy(report[7:], payload)
	if err := c.device.WriteReport(report); err != nil {
		return err
	}
	for sequence := byte(0); sent < len(payload); sequence++ {
		report = make([]byte, reportSize)
		binary.BigEndian.PutUint32(report, c.id)
		report[4] = sequence
		sent += copy(report[5:], payload[sent:])
		if err := c.device.WriteReport(report); err != nil {
			return err
		}
	}
	return nil
}

// receive reads one message of this channel. While ctx lasts it waits through keepalives; once ctx ends it cancels the
// request, and the authenticator then answers with CTAP2_ERR_KEEPALIVE_CANCEL.
func (c *channel) receive(ctx context.Context, limit time.Duration) (byte, []byte, error) {
	deadline := time.Now().Add(limit)
	isCancelled := false
	isPresenceReported := false
	var command byte
	var payload []byte
	var expected int
	var sequence byte
	for {
		if !isCancelled && ctx.Err() != nil {
			isCancelled = true
			_ = c.send(commandCancel, nil)
			// The key answers a cancel within a moment; an unanswered one must not hang.
			deadline = time.Now().Add(2 * time.Second)
		}
		if time.Now().After(deadline) {
			if isCancelled {
				return 0, nil, ctx.Err()
			}
			return 0, nil, errReadTimeout
		}
		report, err := c.device.ReadReport(min(readInterval, time.Until(deadline)))
		if errors.Is(err, errReadTimeout) {
			continue
		}
		if err != nil {
			return 0, nil, err
		}
		if len(report) < 5 || binary.BigEndian.Uint32(report) != c.id {
			continue
		}
		if payload == nil {
			if report[4]&0x80 == 0 || len(report) < 7 {
				continue
			}
			command = report[4]
			expected = int(binary.BigEndian.Uint16(report[5:]))
			if expected > maxMessageSize {
				return 0, nil, errors.New("securitykey: answer too long")
			}
			payload = make([]byte, 0, expected)
			payload = append(payload, report[7:min(len(report), 7+expected)]...)
		} else {
			if report[4] != sequence {
				return 0, nil, errors.New("securitykey: answer out of sequence")
			}
			sequence++
			payload = append(payload, report[5:min(len(report), 5+expected-len(payload))]...)
		}
		if len(payload) < expected {
			continue
		}
		switch command {
		case commandKeepalive:
			if len(payload) > 0 && payload[0] == keepaliveUserPresence && !isPresenceReported && c.onUserPresenceNeeded != nil {
				isPresenceReported = true
				c.onUserPresenceNeeded()
			}
			payload, sequence = nil, 0
			// A key that waits says so about every 100 ms; give it the whole ceremony.
			if !isCancelled {
				deadline = time.Now().Add(limit)
			}
			continue
		case commandError:
			code := byte(0)
			if len(payload) > 0 {
				code = payload[0]
			}
			return 0, nil, fmt.Errorf("securitykey: CTAPHID error %#x", code)
		}
		return command, payload, nil
	}
}

// transact sends a CTAP2 CBOR command and returns the status byte's meaning and the CBOR answer.
func (c *channel) transact(ctx context.Context, command byte, request []byte, limit time.Duration) ([]byte, error) {
	if err := c.send(commandCBOR, append([]byte{command}, request...)); err != nil {
		return nil, err
	}
	answerCommand, payload, err := c.receive(ctx, limit)
	if err != nil {
		return nil, err
	}
	if answerCommand != commandCBOR || len(payload) < 1 {
		return nil, errors.New("securitykey: unexpected answer")
	}
	if payload[0] != 0 {
		return nil, &statusError{code: payload[0]}
	}
	return payload[1:], nil
}

// statusError is a CTAP2 status code other than success.
type statusError struct {
	code byte
}

func (err *statusError) Error() string { return fmt.Sprintf("securitykey: CTAP2 status %#x", err.code) }

const (
	statusInvalidCommand     = 0x01
	statusInvalidParameter   = 0x02
	statusCredentialExcluded = 0x19
	statusUnsupportedOption  = 0x2b
	statusInvalidOption      = 0x2c
	statusKeepaliveCancel    = 0x2d
	statusNoCredentials      = 0x2e
	statusUserActionTimeout  = 0x2f
	statusNotAllowed         = 0x30
	statusPINInvalid         = 0x31
	statusPINBlocked         = 0x32
	statusPINAuthInvalid     = 0x33
	statusPINAuthBlocked     = 0x34
	statusPINNotSet          = 0x35
	statusPINRequired        = 0x36
	statusPINPolicyViolation = 0x37
	statusUnsupportedExt     = 0x16
	statusOperationDenied    = 0x27
	statusUVBlocked          = 0x3c
	statusActionTimeout      = 0x3a
)

func hasStatus(err error, code byte) bool {
	var status *statusError
	return errors.As(err, &status) && status.code == code
}
