package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/crypt"
)

// The answering side of phone approvals: the iPhone lists the Mac's open requests and signs its answer.

// PhoneApprovalRequest is a Mac's request as the phone shows it; times are RFC 3339.
type PhoneApprovalRequest struct {
	RequestID           string `json:"requestId"`
	RequesterDeviceName string `json:"requesterDeviceName"`
	CreatedAt           string `json:"createdAt"`
	ExpiresAt           string `json:"expiresAt"`
	approval.Description
	// ServiceAccountName and VaultNames are set for a service account's sign-in (kind service-account, docs/docs/security/service-accounts.md): the
	// name this account gave it and the vaults the sign-in would read, as this device names them.
	ServiceAccountName string   `json:"serviceAccountName,omitempty"`
	VaultNames         []string `json:"vaultNames,omitempty"`
}

// isServiceAccountRequestValid checks a request the server wrote for one of this account's service accounts.
func isServiceAccountRequestValid(pending apitypes.PendingApproval, request approval.Request, serviceAccountNames map[string]string) bool {
	_, isOwn := serviceAccountNames[pending.ServiceAccountID]
	return isOwn && request.Kind == approval.KindServiceAccount && request.ServiceAccountID == pending.ServiceAccountID &&
		request.RequesterDeviceID == pending.ServiceAccountID
}

// listServiceAccountNames opens the names of this account's service accounts, by ID; the caller holds the mutex.
func (s *Service) listServiceAccountNames(records []apitypes.ServiceAccount) map[string]string {
	names := map[string]string{}
	for _, record := range records {
		name, err := crypt.OpenServiceAccountName(s.unlockedSession.Keyset.UserKey, s.unlockedSession.AccountID, record.ID, record.EncName)
		if err != nil {
			names[record.ID] = "Unnamed service account"
			continue
		}
		names[record.ID] = string(name)
	}
	return names
}

// ListPendingPhoneApprovals opens the other devices' open requests; expired, answered and withdrawn ones are left out.
// A request names the device the server authenticated when it was posted, by that device's name in the account's device
// list: the sealed request's own device name is text anyone with the account's public key could have written, and a
// request whose sealed device ID is not that device, or from a device no longer signed in, is left out.
func ListPendingPhoneApprovals(s *Service) ([]PhoneApprovalRequest, error) {
	apiClient, err := s.getUnlockedClient()
	if err != nil {
		return nil, err
	}
	ownDeviceID, err := s.getOwnDeviceID(apiClient)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), phoneApprovalRequestTimeout)
	defer cancel()
	pendingRequests, err := apiClient.ListPendingApprovals(ctx)
	if err != nil {
		return nil, convertError(err)
	}
	devices, err := apiClient.ListDevices(ctx)
	if err != nil {
		return nil, convertError(err)
	}
	deviceNamesByID := map[string]string{}
	for _, device := range devices {
		deviceNamesByID[device.ID] = device.Name
	}
	var serviceAccounts []apitypes.ServiceAccount
	if slices.ContainsFunc(pendingRequests, func(pending apitypes.PendingApproval) bool { return pending.ServiceAccountID != "" }) {
		if serviceAccounts, err = apiClient.ListServiceAccounts(ctx); err != nil {
			return nil, convertError(err)
		}
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if !s.isUnlocked() || s.unlockedSession.Client != apiClient {
		return nil, ErrLocked
	}
	serviceAccountNames := s.listServiceAccountNames(serviceAccounts)
	requests := []PhoneApprovalRequest{}
	for _, pending := range pendingRequests {
		request, err := approval.OpenRequest(s.unlockedSession.Keyset, s.unlockedSession.AccountID, pending.RequestID, pending.SealedRequest, ownDeviceID, s.config.Now())
		if pending.ServiceAccountID != "" {
			if err == nil && isServiceAccountRequestValid(pending, request, serviceAccountNames) {
				requests = append(requests, s.describeServiceAccountRequest(request, serviceAccountNames[pending.ServiceAccountID]))
			}
			continue
		}
		if request.Kind == approval.KindServiceAccount {
			continue
		}
		deviceName, isSignedIn := deviceNamesByID[pending.RequesterDeviceID]
		if err != nil || !isSignedIn || request.RequesterDeviceID != pending.RequesterDeviceID {
			continue
		}
		requests = append(requests, PhoneApprovalRequest{
			RequestID:           request.RequestID,
			RequesterDeviceName: strings.TrimSuffix(deviceName, ".local"),
			CreatedAt:           request.CreatedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:           request.ExpiresAt.UTC().Format(time.RFC3339Nano),
			Description:         request.Description,
		})
	}
	sort.SliceStable(requests, func(first, second int) bool { return requests[first].CreatedAt < requests[second].CreatedAt })
	return requests, nil
}

// describeServiceAccountRequest names a service account's sign-in and its vaults as this device knows them; the caller
// holds the mutex.
func (s *Service) describeServiceAccountRequest(request approval.Request, serviceAccountName string) PhoneApprovalRequest {
	vaultNames := []string{}
	for _, vaultID := range request.VaultIDs {
		if vault := s.vaultsByID[vaultID]; vault != nil && vault.Name != "" {
			vaultNames = append(vaultNames, vault.Name)
		} else {
			vaultNames = append(vaultNames, "A vault you can't open here")
		}
	}
	return PhoneApprovalRequest{
		RequestID:           request.RequestID,
		RequesterDeviceName: serviceAccountName,
		CreatedAt:           request.CreatedAt.UTC().Format(time.RFC3339Nano),
		ExpiresAt:           request.ExpiresAt.UTC().Format(time.RFC3339Nano),
		Description:         request.Description,
		ServiceAccountName:  serviceAccountName,
		VaultNames:          vaultNames,
	}
}

// AnswerPhoneApproval signs this device's decision and, for a request that offers it, the remember switch; the caller checked Face ID
// or the master password for an approval. Not a method, so the desktop UI cannot call it.
func AnswerPhoneApproval(s *Service, requestID string, isApproved, isRemembered bool) error {
	if !approval.IsValidRequestID(requestID) {
		return errPhoneApprovalGone
	}
	apiClient, err := s.getUnlockedClient()
	if err != nil {
		return err
	}
	ownDeviceID, err := s.getOwnDeviceID(apiClient)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), phoneApprovalRequestTimeout)
	defer cancel()
	stored, err := apiClient.GetApproval(ctx, requestID)
	if apiclient.IsStatus(err, http.StatusNotFound) {
		return errPhoneApprovalGone
	}
	if err != nil {
		return convertError(err)
	}
	if stored.SealedAnswer != nil || stored.IsResolved {
		return errPhoneApprovalGone
	}
	decision := approval.DecisionDeny
	if isApproved {
		decision = approval.DecisionApprove
	}
	s.mutex.Lock()
	if !s.isUnlocked() || s.unlockedSession.Client != apiClient {
		s.mutex.Unlock()
		return ErrLocked
	}
	s.noteActivity()
	now := s.config.Now()
	var sealedAnswer []byte
	var answer approval.Answer
	request, err := approval.OpenRequest(s.unlockedSession.Keyset, s.unlockedSession.AccountID, requestID, stored.SealedRequest, ownDeviceID, now)
	if err == nil && (request.Kind == approval.KindServiceAccount) != (stored.ServiceAccountID != "") {
		err = approval.ErrInvalidRequest
	}
	if err == nil {
		sealedAnswer, answer, err = approval.CreateAnswerWithClearCopy(s.unlockedSession.Keyset, s.unlockedSession.AccountID, stored.SealedRequest, request, decision, isRemembered, ownDeviceID, s.config.DeviceName, now)
	}
	s.mutex.Unlock()
	if errors.Is(err, approval.ErrExpired) {
		return errPhoneApprovalGone
	}
	if err != nil {
		return err
	}
	if stored.ServiceAccountID != "" {
		// The server checks a service account's sign-in itself, so it gets the signed answer in the clear (docs/docs/security/service-accounts.md).
		err = apiClient.AnswerServiceAccountApproval(ctx, requestID, sealedAnswer, &apitypes.ApprovalAnswer{
			RequestID: answer.RequestID, Decision: answer.Decision, AnsweringDeviceID: answer.AnsweringDeviceID,
			AnsweringDeviceName: answer.AnsweringDeviceName, AnsweredAt: answer.AnsweredAt, RequestHash: answer.RequestHash,
			Signature: answer.Signature, IsRemembered: answer.IsRemembered,
		})
	} else {
		err = apiClient.AnswerApproval(ctx, requestID, sealedAnswer)
	}
	if apiclient.IsStatus(err, http.StatusNotFound) || apiclient.IsStatus(err, http.StatusConflict) || apiclient.IsStatus(err, http.StatusGone) {
		return errPhoneApprovalGone
	}
	return convertError(err)
}
