package apitypes

import (
	"time"
)

type Item struct {
	ID        string    `json:"id"`
	Revision  string    `json:"revision"`
	Seq       int64     `json:"seq"`
	Deleted   bool      `json:"deleted"`
	Overview  []byte    `json:"overview"`
	Details   []byte    `json:"details"`
	UpdatedAt time.Time `json:"updatedAt"`
	UpdatedBy string    `json:"updatedBy"`
}

type ChangesResponse struct {
	Items         []Item `json:"items"`
	NextSeq       int64  `json:"nextSeq"`
	More          bool   `json:"more"`
	KeyGeneration int64  `json:"keyGeneration"`
}

// PutItemRequest is sent with an If-Match header carrying the base revision (absent for new items). KeyGeneration is the
// generation of the vault key the item is sealed with: required for organization vaults and checked for any vault when
// set, so an item sealed with a key a rotation replaced is refused with a KeyChangedResponse.
type PutItemRequest struct {
	Revision      string `json:"revision"`
	Deleted       bool   `json:"deleted"`
	Overview      []byte `json:"overview"`
	Details       []byte `json:"details"`
	KeyGeneration int64  `json:"keyGeneration,omitempty"`
	ImportScope   string `json:"importScope,omitempty"`
}

type PutItemResponse struct {
	Seq int64 `json:"seq"`
}

// MoveItemRequest moves a live item to another vault in one step, keeping its ID. BaseRevision is its current revision in
// the source vault; Tombstone is the deleted revision left there (Deleted true) and Moved the item re-encrypted under the
// target vault's key (Deleted false), each with its own new revision and the key generation of its vault.
type MoveItemRequest struct {
	TargetVaultID string         `json:"targetVaultId"`
	BaseRevision  string         `json:"baseRevision"`
	Tombstone     PutItemRequest `json:"tombstone"`
	Moved         PutItemRequest `json:"moved"`
}

// MoveItemResponse holds the new change sequence numbers of the source and target vaults.
type MoveItemResponse struct {
	SourceSeq int64 `json:"sourceSeq"`
	TargetSeq int64 `json:"targetSeq"`
}

type ConflictResponse struct {
	Current *Item `json:"current"`
}

// TrashRetentionDays is how long a deleted item can be restored: the server keeps its last version that long after the
// deletion, whatever the item history retention.
const TrashRetentionDays = 30

// NotInTrashMessage is the 404 of a restore of an item that is not among the vault's recently deleted items.
const NotInTrashMessage = "This item is no longer in Recently deleted."

// TrashedItem is a recently deleted item of GET /vaults/{id}/trash. Revision is the tombstone's revision, the base of
// a restore; Item is the version the delete replaced, sealed as it was saved, which the app opens and seals again.
type TrashedItem struct {
	ID        string    `json:"id"`
	Revision  string    `json:"revision"`
	DeletedAt time.Time `json:"deletedAt"`
	DeletedBy string    `json:"deletedBy"`
	Item      Item      `json:"item"`
}

// RestoreItemRequest brings a recently deleted item back with its ID: BaseRevision is the tombstone's revision, and the
// rest is the item's new revision, sealed with the vault's current key, as for PutItemRequest.
type RestoreItemRequest struct {
	BaseRevision  string `json:"baseRevision"`
	Revision      string `json:"revision"`
	Overview      []byte `json:"overview"`
	Details       []byte `json:"details"`
	KeyGeneration int64  `json:"keyGeneration,omitempty"`
}

// KeyChangedResponse is the 409 that refuses items sealed with a key generation other than the vault's current one: an
// item write, an item move or a vault deletion that moves items. Unlike ConflictResponse it holds no item; the client
// reloads the vault, seals the items again with the current key and retries.
type KeyChangedResponse struct {
	Error        string `json:"error"`
	IsKeyChanged bool   `json:"keyChanged"`
}
