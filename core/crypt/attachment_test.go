package crypt

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func TestAttachmentChunkVector(t *testing.T) {
	key := decodeHex(t, "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	if context := hex.EncodeToString(buildAttachmentChunkContext("item-1", "attachment-1", 1, true)); context != vectorAttachmentChunkContext {
		t.Fatalf("context = %s", context)
	}
	ciphertext := decodeHex(t, vectorAttachmentChunk)
	plaintext, err := OpenAttachmentChunk(key, "item-1", "attachment-1", 1, true, ciphertext)
	if err != nil || string(plaintext) != "the last chunk" {
		t.Fatalf("vector: %q, %v", plaintext, err)
	}
	for _, tampered := range []struct {
		name         string
		itemID       string
		attachmentID string
		index        uint32
		isLast       bool
	}{
		{"another item", "item-2", "attachment-1", 1, true},
		{"another attachment", "item-1", "attachment-2", 1, true},
		{"another index", "item-1", "attachment-1", 0, true},
		{"not the last chunk", "item-1", "attachment-1", 1, false},
	} {
		if _, err := OpenAttachmentChunk(key, tampered.itemID, tampered.attachmentID, tampered.index, tampered.isLast, ciphertext); err == nil {
			t.Errorf("%s: opened", tampered.name)
		}
	}
	if _, err := OpenAttachmentChunk(GenerateAttachmentKey(), "item-1", "attachment-1", 1, true, ciphertext); err == nil {
		t.Error("opened with another K_file")
	}
}

func TestAttachmentChunkSizes(t *testing.T) {
	key := GenerateAttachmentKey()
	full := bytes.Repeat([]byte{7}, AttachmentChunkSize)
	sealed, err := SealAttachmentChunk(key, "item", "file", 0, false, full)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(sealed)) != AttachmentChunkSize+AttachmentChunkOverhead {
		t.Errorf("sealed chunk is %d bytes", len(sealed))
	}
	if opened, err := OpenAttachmentChunk(key, "item", "file", 0, false, sealed); err != nil || !bytes.Equal(opened, full) {
		t.Errorf("open: %v", err)
	}
	if _, err := SealAttachmentChunk(key, "item", "file", 0, false, full[:10]); !errors.Is(err, ErrAttachmentChunkSize) {
		t.Errorf("short middle chunk: %v", err)
	}
	if _, err := SealAttachmentChunk(key, "item", "file", 0, true, append(full, 1)); !errors.Is(err, ErrAttachmentChunkSize) {
		t.Errorf("long last chunk: %v", err)
	}
	// A short chunk sealed as a middle one, by a writer who does not follow the format, still does not open.
	short, _ := Seal(key, []byte("short"), buildAttachmentChunkContext("item", "file", 0, false))
	if _, err := OpenAttachmentChunk(key, "item", "file", 0, false, short); !errors.Is(err, ErrAttachmentChunkSize) {
		t.Errorf("short middle chunk opened: %v", err)
	}
	empty, err := SealAttachmentChunk(key, "item", "file", 0, true, nil)
	if err != nil || len(empty) != AttachmentChunkOverhead {
		t.Errorf("empty file: %d bytes, %v", len(empty), err)
	}
}

func TestAttachmentChunkCounts(t *testing.T) {
	for _, test := range []struct {
		size, count, lastSize int64
	}{
		{0, 1, 0},
		{1, 1, 1},
		{AttachmentChunkSize, 1, AttachmentChunkSize},
		{AttachmentChunkSize + 1, 2, 1},
		{3 * AttachmentChunkSize, 3, AttachmentChunkSize},
	} {
		if count := CountAttachmentChunks(test.size); count != test.count {
			t.Errorf("CountAttachmentChunks(%d) = %d", test.size, count)
		}
		if lastSize := AttachmentChunkPlaintextSize(test.size, test.count-1); lastSize != test.lastSize {
			t.Errorf("last chunk of %d = %d", test.size, lastSize)
		}
		if AttachmentChunkPlaintextSize(test.size, test.count) != -1 || AttachmentChunkPlaintextSize(test.size, -1) != -1 {
			t.Errorf("index past the chunks of %d has a size", test.size)
		}
		if ciphertextSize := AttachmentCiphertextSize(test.size); ciphertextSize != test.size+test.count*AttachmentChunkOverhead {
			t.Errorf("AttachmentCiphertextSize(%d) = %d", test.size, ciphertextSize)
		}
	}
}
