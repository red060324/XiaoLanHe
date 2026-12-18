package password

import (
	"strings"
	"testing"
)

func TestHybridHasherArgon2idAndLegacyBcrypt(t *testing.T) {
	h := HybridHasher{}
	encoded, err := h.Hash("my-pass-1234")
	if err != nil {
		t.Fatalf("Hash err=%v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") {
		t.Fatalf("unexpected argon2id prefix: %q", encoded)
	}
	if h.NeedsRehash(encoded) {
		t.Fatal("fresh argon2id hash should not need rehash")
	}
	if err := h.Compare(encoded, "my-pass-1234"); err != nil {
		t.Fatalf("Compare valid password err=%v", err)
	}
	if err := h.Compare(encoded, "wrong-password"); err == nil {
		t.Fatal("expected error for wrong password")
	}

	legacyHash, err := (Bcrypt{}).Hash("legacy-pass")
	if err != nil {
		t.Fatalf("legacy bcrypt hash err=%v", err)
	}
	if !h.NeedsRehash(legacyHash) {
		t.Fatal("legacy bcrypt hash should need rehash")
	}
	if err := h.Compare(legacyHash, "legacy-pass"); err != nil {
		t.Fatalf("Compare legacy bcrypt err=%v", err)
	}
}
