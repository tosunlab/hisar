package apiclient

import (
	"context"
	"net/url"
	"strconv"

	"github.com/tryhisar/hisar/core/apitypes"
)

func attachmentPath(vaultID, attachmentID string) string {
	return "/api/v1/vaults/" + url.PathEscape(vaultID) + "/attachments/" + url.PathEscape(attachmentID)
}

func attachmentChunkPath(vaultID, attachmentID string, index int64) string {
	return attachmentPath(vaultID, attachmentID) + "/chunks/" + strconv.FormatInt(index, 10)
}

// CreateAttachment records an attachment of a live item before its chunks are uploaded (docs/docs/security/items.md#attachments).
func (c *Client) CreateAttachment(ctx context.Context, vaultID, attachmentID string, request *apitypes.CreateAttachmentRequest) (*apitypes.Attachment, error) {
	var attachment apitypes.Attachment
	return &attachment, c.sendRequest(ctx, "PUT", attachmentPath(vaultID, attachmentID), nil, request, &attachment, nil)
}

func (c *Client) GetAttachment(ctx context.Context, vaultID, attachmentID string) (*apitypes.Attachment, error) {
	var attachment apitypes.Attachment
	return &attachment, c.sendRequest(ctx, "GET", attachmentPath(vaultID, attachmentID), nil, nil, &attachment, nil)
}

func (c *Client) DeleteAttachment(ctx context.Context, vaultID, attachmentID string) error {
	return c.sendRequest(ctx, "DELETE", attachmentPath(vaultID, attachmentID), nil, nil, nil, nil)
}

// PutAttachmentChunk uploads chunk index, sealed with the attachment's K_file.
func (c *Client) PutAttachmentChunk(ctx context.Context, vaultID, attachmentID string, index int64, ciphertext []byte) error {
	return c.sendRequest(ctx, "PUT", attachmentChunkPath(vaultID, attachmentID, index), nil, &apitypes.AttachmentChunk{Ciphertext: ciphertext}, nil, nil)
}

// GetAttachmentChunk downloads chunk index of a complete attachment, still sealed.
func (c *Client) GetAttachmentChunk(ctx context.Context, vaultID, attachmentID string, index int64) ([]byte, error) {
	var chunk apitypes.AttachmentChunk
	err := c.sendRequest(ctx, "GET", attachmentChunkPath(vaultID, attachmentID, index), nil, nil, &chunk, nil)
	return chunk.Ciphertext, err
}
