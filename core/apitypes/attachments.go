package apitypes

// Attachment limits (docs/docs/security/items.md#attachments): the server refuses a larger file, or more files on one item; apps check before uploading.
const (
	MaxAttachmentSize     int64 = 100 << 20
	MaxAttachmentsPerItem       = 64
)

// CreateAttachmentRequest is PUT /vaults/{id}/attachments/{attachmentID}: the live item the file belongs to and the
// size of its plaintext, from which the server knows how many chunks it takes and how large each one is sealed.
type CreateAttachmentRequest struct {
	ItemID string `json:"itemID"`
	Size   int64  `json:"size"`
}

// Attachment is what the server knows of an attachment: never its name or key, which are in the item's sealed details.
// IsComplete reports that every chunk was uploaded; only then can chunks be read.
type Attachment struct {
	ID         string `json:"id"`
	ItemID     string `json:"itemID"`
	Size       int64  `json:"size"`
	ChunkCount int64  `json:"chunkCount"`
	IsComplete bool   `json:"isComplete"`
}

// AttachmentChunk is the body of PUT and the answer of GET /vaults/{id}/attachments/{attachmentID}/chunks/{n}: one
// chunk sealed with the attachment's K_file.
type AttachmentChunk struct {
	Ciphertext []byte `json:"ciphertext"`
}
