// Package crypto предоставляет клиентское шифрование содержимого хранилища.
//
// Секреты шифруются AES-256-GCM. Ключ выводится из мастер-пароля через Argon2id.
// Сервер хранит только шифротекст и никогда не получает мастер-ключ.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	// KeySize — длина ключа AES-256 в байтах.
	KeySize = 32
	// SaltSize — длина соли Argon2 в байтах.
	SaltSize = 16

	argonTime    = 1
	argonMemory  = 64 * 1024
	argonThreads = 4
)

var ErrInvalidCiphertext = errors.New("crypto: invalid ciphertext")

// MasterKey — 32-байтовый ключ AES-256, полученный из мастер-пароля.
type MasterKey []byte

// DeriveKey выводит MasterKey из пароля и соли с помощью Argon2id.
func DeriveKey(password string, salt []byte) MasterKey {
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, KeySize)
}

// NewSalt генерирует криптографически стойкую случайную соль.
func NewSalt() ([]byte, error) {
	salt := make([]byte, SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("crypto: generate salt: %w", err)
	}
	return salt, nil
}

// Encrypt сериализует plaintext в JSON и шифрует его AES-256-GCM.
func Encrypt(key MasterKey, plaintext any) (ciphertext, nonce []byte, err error) {
	raw, err := json.Marshal(plaintext)
	if err != nil {
		return nil, nil, fmt.Errorf("crypto: marshal: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, fmt.Errorf("crypto: new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("crypto: new gcm: %w", err)
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("crypto: generate nonce: %w", err)
	}
	ciphertext = gcm.Seal(nil, nonce, raw, nil)
	return ciphertext, nonce, nil
}

// Decrypt расшифровывает шифротекст, созданный Encrypt, и десериализует JSON в dest.
func Decrypt(key MasterKey, ciphertext, nonce []byte, dest any) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("crypto: new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return fmt.Errorf("crypto: new gcm: %w", err)
	}
	raw, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ErrInvalidCiphertext
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("crypto: unmarshal: %w", err)
	}
	return nil
}
