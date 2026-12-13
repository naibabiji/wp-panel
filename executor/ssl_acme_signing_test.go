package executor

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Verify lego's JWS independently, without a live CA or production account files.
func TestACMEAccountRequestSignature(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /dir", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"newNonce":"https://%s/nonce","newAccount":"https://%s/account","newOrder":"https://%s/order"}`, r.Host, r.Host, r.Host)
	})
	mux.HandleFunc("HEAD /nonce", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Replay-Nonce", "dGVzdA") })
	mux.HandleFunc("POST /account", func(w http.ResponseWriter, r *http.Request) {
		var jws struct{ Protected, Payload, Signature string }
		if err := json.NewDecoder(r.Body).Decode(&jws); err != nil {
			t.Error(err)
			http.Error(w, "invalid JWS", 400)
			return
		}
		sig, err := base64.RawURLEncoding.DecodeString(jws.Signature)
		digest := sha256.Sum256([]byte(jws.Protected + "." + jws.Payload))
		if err != nil || len(sig) != 64 || !ecdsa.Verify(&key.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			t.Error("invalid ES256 signature")
			http.Error(w, "invalid signature", 400)
			return
		}
		w.Header().Set("Location", "https://"+r.Host+"/account/1")
		fmt.Fprint(w, `{"status":"valid"}`)
	})
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGO_CA_CERTIFICATES", ca)
	t.Setenv("LEGO_CA_SERVER_NAME", "")
	client, err := newACMEClient(&acmeUser{Email: "test@example.org", key: key}, server.URL+"/dir")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := client.Registration.ResolveAccountByKey()
	if err != nil {
		t.Fatal(err)
	}
	if reg.URI != server.URL+"/account/1" {
		t.Fatalf("unexpected account URI %q", reg.URI)
	}
}

func TestACMEChallengeFilename(t *testing.T) {
	root := t.TempDir()
	provider := webrootProvider{webroot: root}
	for _, token := range []string{"", ".", "..", "a/b", "a\\b", "bad=", "bad\n"} {
		if provider.Present("example.org", token, "test") == nil || provider.CleanUp("example.org", token, "test") == nil {
			t.Fatalf("accepted %q", token)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".well-known")); !os.IsNotExist(err) {
		t.Fatal("invalid token created a directory")
	}
	token := "Test_123-abc"
	if err := provider.Present("example.org", token, "value"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".well-known", "acme-challenge", token)
	if data, err := os.ReadFile(path); err != nil || string(data) != "value" {
		t.Fatal("challenge not written")
	}
	if err := provider.CleanUp("example.org", token, "value"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("challenge not removed")
	}
}
