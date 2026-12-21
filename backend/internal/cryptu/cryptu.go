package cryptu

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/rs/zerolog/log"
)

const cipherPrefix = "enc:v1:"

var ErrNoKey = errors.New("SENDCHANNEL_KEK_HEX not configured")

// plaintextFallbackWarned makes sure the "storing this in plaintext" warning
// below fires once per process, not once per relay credential saved.
var plaintextFallbackWarned sync.Once

func loadKey() ([]byte, error) {
	hexKey := strings.TrimSpace(os.Getenv("SENDCHANNEL_KEK_HEX"))
	if hexKey == "" {
		return nil, ErrNoKey
	}
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("SENDCHANNEL_KEK_HEX must be 32 bytes (64 hex chars)")
	}
	return key, nil
}

// ValidateKey verifies that the process has a usable 256-bit key-encryption
// key. Production startup calls this before opening the database so an absent
// or malformed key can never silently downgrade secret storage to plaintext.
func ValidateKey() error {
	_, err := loadKey()
	return err
}

// EncryptString 把明文加密为 enc:v1:<nonce_hex>:<ciphertext_hex> 格式
// 如果 KEK 未配置,返回原明文(向后兼容)
func EncryptString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := loadKey()
	if err == ErrNoKey {
		// Backward compat: store plaintext when KEK missing. This puts real
		// credentials (relay API keys, SMTP passwords) in the database
		// unencrypted, so make sure whoever runs this deployment knows.
		plaintextFallbackWarned.Do(func() {
			log.Warn().Msg("SENDCHANNEL_KEK_HEX is not set: outbound relay credentials are being stored in PLAINTEXT. Set SENDCHANNEL_KEK_HEX (32 random bytes, hex-encoded) to encrypt them at rest.")
		})
		return plain, nil
	}
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plain), nil)
	return cipherPrefix + hex.EncodeToString(nonce) + ":" + hex.EncodeToString(ciphertext), nil
}

// DecryptString 解密 enc:v1: 前缀的密文,无前缀的当作明文(向后兼容)
func DecryptString(stored string) (string, error) {
	if !strings.HasPrefix(stored, cipherPrefix) {
		return stored, nil
	}
	body := strings.TrimPrefix(stored, cipherPrefix)
	parts := strings.SplitN(body, ":", 2)
	if len(parts) != 2 {
		return "", errors.New("malformed cipher")
	}
	nonce, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	ciphertext, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	key, err := loadKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
