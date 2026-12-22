package gateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kccarlos/herdr-sheepdog/internal/config"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/onboard"
)

// key is what this computer proves itself with: the public key's 65 raw bytes, and the
// computer's id made from them.
type key struct {
	*ecdsa.PrivateKey
	public []byte
	id     string
}

// loadKey reads the key, or makes it on first use. A damaged file is an error, never
// replaced: with a new key it is another computer.
func loadKey(path string) (k key, err error) {
	if k.PrivateKey, err = readKey(path); err != nil {
		return k, err
	}
	if k.PrivateKey == nil {
		if k.PrivateKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return k, err
		}
		raw, err := k.Bytes()
		if err != nil {
			return k, err
		}
		if err = factory.WriteJSON(path, raw); err != nil {
			return k, err
		}
	}
	k.public, err = k.PublicKey.Bytes()
	sum := sha256.Sum256(k.public)
	k.id = hex.EncodeToString(sum[:16])
	return k, err
}

// readKey gives nil where there is no key yet.
func readKey(path string) (*ecdsa.PrivateKey, error) {
	var raw []byte
	if found, err := readJSON(path, &raw); err != nil || !found {
		return nil, err
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("gateway: %s does not hold a key", path)
	}
	return k, nil
}

// Check reads the key and the list for sheepdog doctor, and makes neither.
func Check(c config.Config) (out []onboard.Result) {
	if c.Assistants.GatewayURL == "" {
		return nil
	}
	_, key := readKey(filepath.Join(c.DataDir, "tls", "gateway_key"))
	_, list := readJSON(filepath.Join(c.DataDir, "assistants.json"), new(book))
	for _, err := range []error{key, list} {
		if err != nil {
			out = append(out, onboard.Result{Name: "assistants", Status: onboard.Fail, Detail: err.Error(), Fix: "restore the file, or delete it, restart sheepdog and connect your assistants again"})
		}
	}
	return out
}

// sign gives r and s, 32 bytes each.
func (k key) sign(text string) ([]byte, error) {
	sum := sha256.Sum256([]byte(text))
	r, s, err := ecdsa.Sign(rand.Reader, k.PrivateKey, sum[:])
	if err != nil {
		return nil, err
	}
	return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...), nil
}

// readJSON says whether the file is there. Its error never quotes the content.
func readJSON(path string, v any) (bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("gateway: %w", err)
	}
	if json.Unmarshal(raw, v) != nil {
		return false, fmt.Errorf("gateway: %s is damaged", path)
	}
	return true, nil
}
