package apiclient

import (
	"context"
	"net/url"

	"github.com/tryhisar/hisar/core/apitypes"
)

func (c *Client) CreateApproval(ctx context.Context, request *apitypes.CreateApprovalRequest) error {
	return c.sendRequest(ctx, "POST", "/api/v1/approvals", nil, request, nil, nil)
}

func (c *Client) ListPendingApprovals(ctx context.Context) ([]apitypes.PendingApproval, error) {
	var pendingRequests []apitypes.PendingApproval
	return pendingRequests, c.sendRequest(ctx, "GET", "/api/v1/approvals", nil, nil, &pendingRequests, nil)
}

func (c *Client) GetApproval(ctx context.Context, requestID string) (*apitypes.Approval, error) {
	var approval apitypes.Approval
	return &approval, c.sendRequest(ctx, "GET", "/api/v1/approvals/"+url.PathEscape(requestID), nil, nil, &approval, nil)
}

func (c *Client) AnswerApproval(ctx context.Context, requestID string, sealedAnswer []byte) error {
	return c.sendRequest(ctx, "POST", "/api/v1/approvals/"+url.PathEscape(requestID)+"/answer", nil, &apitypes.AnswerApprovalRequest{SealedAnswer: sealedAnswer}, nil, nil)
}

// AnswerServiceAccountApproval answers a service-account request (docs/docs/security/service-accounts.md): the sealed answer for the relay and the same
// signed answer in the clear, which the server checks.
func (c *Client) AnswerServiceAccountApproval(ctx context.Context, requestID string, sealedAnswer []byte, answer *apitypes.ApprovalAnswer) error {
	return c.sendRequest(ctx, "POST", "/api/v1/approvals/"+url.PathEscape(requestID)+"/answer", nil, &apitypes.AnswerApprovalRequest{SealedAnswer: sealedAnswer, ServiceAccountAnswer: answer}, nil, nil)
}

func (c *Client) ResolveApproval(ctx context.Context, requestID string) error {
	return c.sendRequest(ctx, "DELETE", "/api/v1/approvals/"+url.PathEscape(requestID), nil, nil, nil, nil)
}

// SetApprovalLiveActivity gives the server the relay handle of the Live Activity this phone shows for a request, so
// the server ends it when the request closes.
func (c *Client) SetApprovalLiveActivity(ctx context.Context, requestID, handle string) error {
	return c.sendRequest(ctx, "PUT", "/api/v1/approvals/"+url.PathEscape(requestID)+"/live-activity", nil, &apitypes.ApprovalLiveActivityRequest{Handle: handle}, nil, nil)
}
