// Package vault предоставляет высокоуровневые helpers шифрования/дешифрования payload vault.
package vault

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/tkalexx/gophkeeper/internal/client/local"
	"github.com/tkalexx/gophkeeper/internal/crypto"
	"github.com/tkalexx/gophkeeper/internal/domain"
)

// checkPlain шифруется при register/login, чтобы позже проверить мастер-пароль.
const checkPlain = "gophkeeper-master-key-ok"

// Unlock выводит мастер-ключ и проверяет его по сохранённому check-blob.
func Unlock(sess *local.Session, password string) (crypto.MasterKey, error) {
	key := crypto.DeriveKey(password, sess.Salt)
	var got string
	if err := crypto.Decrypt(key, sess.MasterKeyCheck, sess.MasterKeyNonce, &got); err != nil {
		return nil, fmt.Errorf("wrong master password")
	}
	if got != checkPlain {
		return nil, fmt.Errorf("wrong master password")
	}
	return key, nil
}

// NewSessionCrypto создаёт случайный salt и материал проверки мастер-ключа.
func NewSessionCrypto(password string) (salt, check, nonce []byte, key crypto.MasterKey, err error) {
	salt, err = crypto.NewSalt()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return SessionCryptoFromSalt(password, salt)
}

// SessionCryptoFromSalt строит check-blob для уже известной соли (логин на другом устройстве).
func SessionCryptoFromSalt(password string, salt []byte) (outSalt, check, nonce []byte, key crypto.MasterKey, err error) {
	outSalt = append([]byte(nil), salt...)
	key = crypto.DeriveKey(password, outSalt)
	check, nonce, err = crypto.Encrypt(key, checkPlain)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return outSalt, check, nonce, key, nil
}

// EncryptLogin шифрует login-payload в dirty локальную запись.
func EncryptLogin(key crypto.MasterKey, p domain.LoginPayload) (*local.LocalItem, error) {
	return encryptNew(key, domain.TypeLogin, p)
}

// EncryptText шифрует текстовый payload.
func EncryptText(key crypto.MasterKey, p domain.TextPayload) (*local.LocalItem, error) {
	return encryptNew(key, domain.TypeText, p)
}

// EncryptBinary шифрует бинарный payload.
func EncryptBinary(key crypto.MasterKey, p domain.BinaryPayload) (*local.LocalItem, error) {
	return encryptNew(key, domain.TypeBinary, p)
}

// EncryptCard шифрует payload банковской карты.
func EncryptCard(key crypto.MasterKey, p domain.CardPayload) (*local.LocalItem, error) {
	return encryptNew(key, domain.TypeCard, p)
}

// EncryptOTP шифрует OTP-payload.
func EncryptOTP(key crypto.MasterKey, p domain.OTPPayload) (*local.LocalItem, error) {
	return encryptNew(key, domain.TypeOTP, p)
}

func encryptNew(key crypto.MasterKey, typ domain.ItemType, payload any) (*local.LocalItem, error) {
	ct, nonce, err := crypto.Encrypt(key, payload)
	if err != nil {
		return nil, err
	}
	return &local.LocalItem{
		VaultItem: domain.VaultItem{
			ID:      uuid.NewString(),
			Type:    typ,
			Payload: ct,
			Nonce:   nonce,
		},
		Dirty:            true,
		ExpectedRevision: 0,
	}, nil
}

// DecryptInto расшифровывает payload записи в dest.
func DecryptInto(key crypto.MasterKey, it *local.LocalItem, dest any) error {
	return crypto.Decrypt(key, it.Payload, it.Nonce, dest)
}

// NameOf расшифровывает только имя для отображения любого типа записи.
func NameOf(key crypto.MasterKey, it *local.LocalItem) (string, error) {
	switch it.Type {
	case domain.TypeLogin:
		var p domain.LoginPayload
		if err := DecryptInto(key, it, &p); err != nil {
			return "", err
		}
		return p.Name, nil
	case domain.TypeText:
		var p domain.TextPayload
		if err := DecryptInto(key, it, &p); err != nil {
			return "", err
		}
		return p.Name, nil
	case domain.TypeBinary:
		var p domain.BinaryPayload
		if err := DecryptInto(key, it, &p); err != nil {
			return "", err
		}
		return p.Name, nil
	case domain.TypeCard:
		var p domain.CardPayload
		if err := DecryptInto(key, it, &p); err != nil {
			return "", err
		}
		return p.Name, nil
	case domain.TypeOTP:
		var p domain.OTPPayload
		if err := DecryptInto(key, it, &p); err != nil {
			return "", err
		}
		return p.Name, nil
	default:
		return "", fmt.Errorf("unknown type %q", it.Type)
	}
}
