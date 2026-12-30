package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	pbkdf2passwords "PBKDF2-passwords"
	"PBKDF2-passwords/pseudoterminal"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	built := filepath.Join(t.TempDir(), "david")
	if printed, err := exec.Command("go", "build", "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("the build failed: %v\n%s", err, printed)
	}
	return built
}

func TestHashPrintsAHashOfATypedPassword(t *testing.T) {
	const typedPassword = "a typed password"
	printed, err := pseudoterminal.Hash(buildBinary(t), typedPassword)
	if err != nil {
		t.Fatal(err)
	}
	check, err := pbkdf2passwords.NameFirst.Read(strings.TrimSuffix(string(printed), "\n"), nil)
	if err != nil || !strings.HasPrefix(string(printed), "pbkdf2-sha256$600000$") || !check.AcceptsCached(typedPassword) || check.AcceptsCached(typedPassword+"\n") {
		t.Fatalf("the hash command printed %q, which reads with %v", printed, err)
	}
}
