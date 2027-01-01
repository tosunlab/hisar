package crypt

import (
	"bytes"
	"encoding/hex"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestArgon2Vectors(t *testing.T) {
	for variant, want := range map[Argon2Variant]string{Argon2d: vectorArgon2dTag, Argon2i: vectorArgon2iTag, Argon2id: vectorArgon2idTag} {
		tag, err := DeriveArgon2(Argon2Input{
			Variant: variant, Version: Argon2Version13, Password: bytes.Repeat([]byte{1}, 32), Salt: bytes.Repeat([]byte{2}, 16),
			Secret: bytes.Repeat([]byte{3}, 8), AssociatedData: bytes.Repeat([]byte{4}, 12), Time: 3, MemoryKiB: 32, Threads: 4, KeyLength: 32,
		})
		if err != nil || hex.EncodeToString(tag) != want {
			t.Errorf("variant %d = %x %v, want %s", variant, tag, err, want)
		}
	}
}

// Argon2id without a secret or associated data must match golang.org/x/crypto/argon2, including odd memory sizes.
func TestArgon2MatchesXCrypto(t *testing.T) {
	for _, memory := range []uint32{64, 100, 1024} {
		for _, threads := range []uint8{1, 3} {
			want := argon2.IDKey([]byte("password"), []byte("somesaltsomesalt"), 2, memory, threads, 32)
			tag, err := DeriveArgon2(Argon2Input{Variant: Argon2id, Version: Argon2Version13, Password: []byte("password"), Salt: []byte("somesaltsomesalt"), Time: 2, MemoryKiB: memory, Threads: uint32(threads), KeyLength: 32})
			if err != nil || !bytes.Equal(tag, want) {
				t.Errorf("m=%d p=%d: %x %v, want %x", memory, threads, tag, err, want)
			}
		}
	}
	if _, err := DeriveArgon2(Argon2Input{Variant: Argon2d, Version: 0x12, Time: 1, MemoryKiB: 8, Threads: 1, KeyLength: 32}); err == nil {
		t.Error("an unknown version was accepted")
	}
}
