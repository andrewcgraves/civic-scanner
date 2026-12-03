package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBinaryHoldsNoWebhookSender(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "api")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil { //nolint:gosec
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command("go", "tool", "nm", bin).Output() //nolint:gosec
	if err != nil {
		t.Fatalf("go tool nm: %v", err)
	}
	symbols := string(out)
	const pkg = "civic-scanner/api/internal/webhooks."
	if !strings.Contains(symbols, pkg+"NewSealer") {
		t.Fatal("the symbol table has no webhooks.NewSealer; the check below would prove nothing")
	}
	for _, sender := range []string{pkg + "NewSender", pkg + "(*Sender).Send", pkg + "(*Delivery)."} {
		if strings.Contains(symbols, sender) {
			t.Errorf("the API binary links %s, which posts to customer endpoints", sender)
		}
	}
}
