package crypt

import (
	"encoding/binary"
	"errors"
)

// AttachmentChunkSize is the plaintext of every chunk of an attachment but the last, which holds the rest: between 0
// and AttachmentChunkSize bytes, so an empty file is one empty last chunk (docs/docs/security/items.md#attachments).
const AttachmentChunkSize = 64 << 10

// AttachmentChunkOverhead is what sealing adds to a chunk: the version byte, the 24-byte nonce and the 16-byte tag.
const AttachmentChunkOverhead = 1 + 24 + 16

const attachmentChunkLabel = "hisar/v1/attachment-chunk"

// ErrAttachmentChunkSize is a chunk whose plaintext does not have the size its position requires.
var ErrAttachmentChunkSize = errors.New("crypt: attachment chunk has the wrong size")

// GenerateAttachmentKey returns a random K_file. It is kept in the item's sealed details, so it inherits the vault key.
func GenerateAttachmentKey() []byte { return GenerateKey() }

// CountAttachmentChunks is how many chunks a file of size bytes is sealed in: at least one.
func CountAttachmentChunks(size int64) int64 {
	if size <= 0 {
		return 1
	}
	return (size + AttachmentChunkSize - 1) / AttachmentChunkSize
}

// AttachmentChunkPlaintextSize is the plaintext size of chunk index of a file of size bytes, or -1 for an index past its
// last chunk.
func AttachmentChunkPlaintextSize(size, index int64) int64 {
	count := CountAttachmentChunks(size)
	switch {
	case index < 0 || index >= count:
		return -1
	case index < count-1:
		return AttachmentChunkSize
	}
	return size - (count-1)*AttachmentChunkSize
}

// AttachmentCiphertextSize is what a file of size bytes takes sealed: its plaintext plus the overhead of each chunk.
func AttachmentCiphertextSize(size int64) int64 {
	return size + CountAttachmentChunks(size)*AttachmentChunkOverhead
}

// buildAttachmentChunkContext binds a chunk to its item, its attachment, its index and whether it is the last one, so a
// server can neither move a chunk to another position or file, nor drop chunks from the end, without failing to open.
func buildAttachmentChunkContext(itemID, attachmentID string, index uint32, isLast bool) []byte {
	last := byte(0)
	if isLast {
		last = 1
	}
	return encodeContext(attachmentChunkLabel, itemID, attachmentID, string(binary.BigEndian.AppendUint32(nil, index)), string([]byte{last}))
}

func checkAttachmentChunkSize(plaintextSize int, isLast bool) error {
	if plaintextSize > AttachmentChunkSize || (!isLast && plaintextSize != AttachmentChunkSize) {
		return ErrAttachmentChunkSize
	}
	return nil
}

// SealAttachmentChunk seals chunk index of an attachment with its K_file. Every chunk but the last holds exactly
// AttachmentChunkSize bytes.
func SealAttachmentChunk(fileKey []byte, itemID, attachmentID string, index uint32, isLast bool, plaintext []byte) ([]byte, error) {
	if err := checkAttachmentChunkSize(len(plaintext), isLast); err != nil {
		return nil, err
	}
	return Seal(fileKey, plaintext, buildAttachmentChunkContext(itemID, attachmentID, index, isLast))
}

// OpenAttachmentChunk opens chunk index, refusing one sealed for another item, attachment, index or last flag, and one
// whose plaintext does not have the size its position requires.
func OpenAttachmentChunk(fileKey []byte, itemID, attachmentID string, index uint32, isLast bool, ciphertext []byte) ([]byte, error) {
	plaintext, err := Open(fileKey, ciphertext, buildAttachmentChunkContext(itemID, attachmentID, index, isLast))
	if err != nil {
		return nil, err
	}
	if err := checkAttachmentChunkSize(len(plaintext), isLast); err != nil {
		clear(plaintext)
		return nil, err
	}
	return plaintext, nil
}
