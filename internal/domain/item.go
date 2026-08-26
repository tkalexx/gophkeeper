package domain

import "time"

type ItemType string

const (
	// TypeLogin хранит пару логин/пароль.
	TypeLogin  ItemType = "login"
	TypeText   ItemType = "text"
	TypeBinary ItemType = "binary"
	// TypeCard хранит данные банковской карты.
	TypeCard ItemType = "card"
	// TypeOTP хранит секрет TOTP для одноразовых паролей.
	TypeOTP ItemType = "otp"
)

// Valid сообщает, является ли t известным типом записи.
func (t ItemType) Valid() bool {
	switch t {
	case TypeLogin, TypeText, TypeBinary, TypeCard, TypeOTP:
		return true
	default:
		return false
	}
}

// VaultItem — синхронизируемая зашифрованная запись хранилища на сервере.
type VaultItem struct {
	// ID — UUID, сгенерированный клиентом.
	ID     string   `json:"id"`
	UserID string   `json:"user_id,omitempty"`
	Type   ItemType `json:"type"`
	// Payload — шифротекст AES-GCM сериализованного открытого содержимого.
	Payload []byte `json:"payload"`
	// Nonce — nonce AES-GCM для Payload.
	Nonce []byte `json:"nonce"`
	// Revision — монотонно растущий счётчик синхронизации на стороне сервера.
	Revision  int64     `json:"revision"`
	Deleted   bool      `json:"deleted"`
	UpdatedAt time.Time `json:"updated_at"`
}

// LoginPayload — расшифрованное содержимое для TypeLogin.
type LoginPayload struct {
	Name     string `json:"name"`
	Login    string `json:"login"`
	Password string `json:"password"`
	URL      string `json:"url,omitempty"`
	Meta     string `json:"meta,omitempty"`
}

// TextPayload — расшифрованное содержимое для TypeText.
type TextPayload struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Meta string `json:"meta,omitempty"`
}

// BinaryPayload — расшифрованное содержимое для TypeBinary.
type BinaryPayload struct {
	Name     string `json:"name"`
	Filename string `json:"filename,omitempty"`
	Data     []byte `json:"data"`
	Meta     string `json:"meta,omitempty"`
}

// CardPayload — расшифрованное содержимое для TypeCard.
type CardPayload struct {
	Name   string `json:"name"`
	Number string `json:"number"`
	Holder string `json:"holder"`
	Expiry string `json:"expiry"`
	CVV    string `json:"cvv"`
	Bank   string `json:"bank,omitempty"`
	Meta   string `json:"meta,omitempty"`
}

// OTPPayload — расшифрованное содержимое для TypeOTP (TOTP).
type OTPPayload struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
	Issuer string `json:"issuer,omitempty"`
	Digits int    `json:"digits,omitempty"`
	Period int    `json:"period,omitempty"`
	Meta   string `json:"meta,omitempty"`
}

// User представляет учётную запись пользователя.
type User struct {
	ID           string    `json:"id"`
	Login        string    `json:"login"`
	PasswordHash string    `json:"-"`
	Salt         []byte    `json:"salt,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
