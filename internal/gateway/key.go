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

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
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
	var raw []byte
	if found, err := readJSON(path, &raw); err != nil {
		return k, err
	} else if found {
		if k.PrivateKey, err = ecdsa.ParseRawPrivateKey(elliptic.P256(), raw); err != nil {
			return k, fmt.Errorf("gateway: %s does not hold a key", path)
		}
	} else {
		if k.PrivateKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return k, err
		}
		if raw, err = k.Bytes(); err != nil {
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
