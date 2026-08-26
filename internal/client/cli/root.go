// Package cli реализует дерево команд Cobra клиента GophKeeper.
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/tkalexx/gophkeeper/internal/client/api"
	"github.com/tkalexx/gophkeeper/internal/client/config"
	"github.com/tkalexx/gophkeeper/internal/client/local"
	"github.com/tkalexx/gophkeeper/internal/client/otp"
	"github.com/tkalexx/gophkeeper/internal/client/sync"
	"github.com/tkalexx/gophkeeper/internal/client/vault"
	"github.com/tkalexx/gophkeeper/internal/crypto"
	"github.com/tkalexx/gophkeeper/internal/domain"
	"github.com/tkalexx/gophkeeper/pkg/version"
)

// NewRoot собирает корневую команду cobra.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "gophkeeper",
		Short: "GophKeeper — secure personal vault CLI",
		Long:  "Client for the GophKeeper password manager. Data is encrypted locally before sync.",
	}
	root.AddCommand(
		newVersionCmd(),
		newRegisterCmd(),
		newLoginCmd(),
		newLogoutCmd(),
		newSyncCmd(),
		newListCmd(),
		newGetCmd(),
		newAddCmd(),
		newDeleteCmd(),
		newOTPCmd(),
	)
	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print client version and build date",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Println(version.Info())
		},
	}
}

func newRegisterCmd() *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "register",
		Short: "Register a new account on the server",
		RunE: func(_ *cobra.Command, _ []string) error {
			login, err := prompt("Login: ")
			if err != nil {
				return err
			}
			pass, err := promptSecret("Password (min 8): ")
			if err != nil {
				return err
			}
			pass2, err := promptSecret("Repeat password: ")
			if err != nil {
				return err
			}
			if pass != pass2 {
				return fmt.Errorf("passwords do not match")
			}
			if len(pass) < 8 {
				return fmt.Errorf("password min 8 chars")
			}
			paths, err := config.DefaultPaths()
			if err != nil {
				return err
			}
			st, err := local.New(paths.DBPath)
			if err != nil {
				return err
			}
			defer st.Close()

			client := api.New(server)
			salt, check, nonce, _, err := vault.NewSessionCrypto(pass)
			if err != nil {
				return err
			}
			authResp, err := client.Register(login, pass, salt)
			if err != nil {
				return err
			}
			if err := st.SaveSession(local.Session{
				ServerURL:      server,
				Login:          login,
				Token:          authResp.Token,
				Salt:           salt,
				MasterKeyCheck: check,
				MasterKeyNonce: nonce,
			}); err != nil {
				return err
			}
			fmt.Println("Registered and signed in. Vault ready.")
			return nil
		},
	}
	cmd.Flags().StringVar(&server, "server", config.DefaultServerURL(), "server base URL")
	return cmd
}

func newLoginCmd() *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate and open local vault",
		RunE: func(_ *cobra.Command, _ []string) error {
			login, err := prompt("Login: ")
			if err != nil {
				return err
			}
			pass, err := promptSecret("Password: ")
			if err != nil {
				return err
			}
			paths, err := config.DefaultPaths()
			if err != nil {
				return err
			}
			st, err := local.New(paths.DBPath)
			if err != nil {
				return err
			}
			defer st.Close()

			client := api.New(server)
			authResp, err := client.Login(login, pass)
			if err != nil {
				return err
			}
			if len(authResp.Salt) == 0 {
				return fmt.Errorf("server did not return vault salt")
			}

			// Соль общая для аккаунта: при том же логине и соли переиспользуем локальный vault.
			sess, err := st.LoadSession()
			if err == nil && sess.Login == login && bytes.Equal(sess.Salt, authResp.Salt) {
				if _, err := vault.Unlock(sess, pass); err != nil {
					return fmt.Errorf("local vault password mismatch; remove %s to reset local data", paths.DBPath)
				}
				sess.Token = authResp.Token
				sess.ServerURL = server
				if err := st.SaveSession(*sess); err != nil {
					return err
				}
			} else {
				_ = st.Clear()
				salt, check, nonce, _, err := vault.SessionCryptoFromSalt(pass, authResp.Salt)
				if err != nil {
					return err
				}
				if err := st.SaveSession(local.Session{
					ServerURL:      server,
					Login:          login,
					Token:          authResp.Token,
					Salt:           salt,
					MasterKeyCheck: check,
					MasterKeyNonce: nonce,
				}); err != nil {
					return err
				}
			}
			fmt.Println("Logged in. Run: gophkeeper sync")
			return nil
		},
	}
	cmd.Flags().StringVar(&server, "server", config.DefaultServerURL(), "server base URL")
	return cmd
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Clear local session and vault cache",
		RunE: func(_ *cobra.Command, _ []string) error {
			paths, err := config.DefaultPaths()
			if err != nil {
				return err
			}
			st, err := local.New(paths.DBPath)
			if err != nil {
				return err
			}
			defer st.Close()
			if err := st.Clear(); err != nil {
				return err
			}
			fmt.Println("Local vault cleared.")
			return nil
		},
	}
}

func newSyncCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Push local changes and pull remote updates",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, client, _, err := openAuthed()
			if err != nil {
				return err
			}
			defer st.Close()
			res, err := sync.New(st, client).Run()
			if err != nil {
				return err
			}
			fmt.Printf("Synced: pushed=%d pulled=%d revision=%d\n", res.Pushed, res.Pulled, res.Revision)
			if len(res.Conflicts) > 0 {
				fmt.Printf("Conflicts (server won after pull): %s\n", strings.Join(res.Conflicts, ", "))
			}
			return nil
		},
	}
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List local vault items (decrypts names)",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			items, err := st.List()
			if err != nil {
				return err
			}
			if len(items) == 0 {
				fmt.Println("(empty)")
				return nil
			}
			for _, it := range items {
				name, err := vault.NameOf(key, &it)
				if err != nil {
					name = "?"
				}
				dirty := ""
				if it.Dirty {
					dirty = " *"
				}
				fmt.Printf("%s\t%s\t%s%s\n", it.ID, it.Type, name, dirty)
			}
			return nil
		},
	}
}

func newGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show a decrypted vault item as JSON",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			it, err := st.Get(args[0])
			if err != nil {
				return err
			}
			payload, err := decryptAny(key, it)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"id":      it.ID,
				"type":    it.Type,
				"payload": payload,
			})
		},
	}
}

func newAddCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a vault item",
	}
	cmd.AddCommand(
		newAddLoginCmd(),
		newAddTextCmd(),
		newAddBinaryCmd(),
		newAddCardCmd(),
		newAddOTPCmd(),
	)
	return cmd
}

func newAddLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Add a login/password entry",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			p := domain.LoginPayload{}
			p.Name, _ = prompt("Name: ")
			p.Login, _ = prompt("Login: ")
			p.Password, _ = promptSecret("Password: ")
			p.URL, _ = prompt("URL (optional): ")
			p.Meta, _ = prompt("Meta (optional): ")
			it, err := vault.EncryptLogin(key, p)
			if err != nil {
				return err
			}
			if err := st.UpsertLocal(*it); err != nil {
				return err
			}
			fmt.Println(it.ID)
			return nil
		},
	}
}

func newAddTextCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "text",
		Short: "Add a text note",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			p := domain.TextPayload{}
			p.Name, _ = prompt("Name: ")
			p.Text, _ = prompt("Text: ")
			p.Meta, _ = prompt("Meta (optional): ")
			it, err := vault.EncryptText(key, p)
			if err != nil {
				return err
			}
			if err := st.UpsertLocal(*it); err != nil {
				return err
			}
			fmt.Println(it.ID)
			return nil
		},
	}
}

func newAddBinaryCmd() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "binary",
		Short: "Add a binary blob from a file",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			p := domain.BinaryPayload{Filename: file, Data: data}
			p.Name, _ = prompt("Name: ")
			p.Meta, _ = prompt("Meta (optional): ")
			it, err := vault.EncryptBinary(key, p)
			if err != nil {
				return err
			}
			if err := st.UpsertLocal(*it); err != nil {
				return err
			}
			fmt.Println(it.ID)
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "path to file")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newAddCardCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "card",
		Short: "Add a bank card entry",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			p := domain.CardPayload{}
			p.Name, _ = prompt("Name: ")
			p.Number, _ = prompt("Number: ")
			p.Holder, _ = prompt("Holder: ")
			p.Expiry, _ = prompt("Expiry (MM/YY): ")
			p.CVV, _ = promptSecret("CVV: ")
			p.Bank, _ = prompt("Bank (optional): ")
			p.Meta, _ = prompt("Meta (optional): ")
			it, err := vault.EncryptCard(key, p)
			if err != nil {
				return err
			}
			if err := st.UpsertLocal(*it); err != nil {
				return err
			}
			fmt.Println(it.ID)
			return nil
		},
	}
}

func newAddOTPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "otp",
		Short: "Add a TOTP secret",
		RunE: func(_ *cobra.Command, _ []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			p := domain.OTPPayload{Digits: 6, Period: 30}
			p.Name, _ = prompt("Name: ")
			p.Secret, _ = prompt("Base32 secret: ")
			p.Issuer, _ = prompt("Issuer (optional): ")
			p.Meta, _ = prompt("Meta (optional): ")
			it, err := vault.EncryptOTP(key, p)
			if err != nil {
				return err
			}
			if err := st.UpsertLocal(*it); err != nil {
				return err
			}
			fmt.Println(it.ID)
			return nil
		},
	}
}

func newDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a vault item (synced as tombstone)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			st, _, _, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			if err := st.MarkDeleted(args[0]); err != nil {
				return err
			}
			fmt.Println("deleted (run sync to push)")
			return nil
		},
	}
}

func newOTPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "otp <id>",
		Short: "Generate current TOTP code for an OTP item",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			st, _, key, err := openUnlocked()
			if err != nil {
				return err
			}
			defer st.Close()
			it, err := st.Get(args[0])
			if err != nil {
				return err
			}
			if it.Type != domain.TypeOTP {
				return fmt.Errorf("item is not otp")
			}
			var p domain.OTPPayload
			if err := vault.DecryptInto(key, it, &p); err != nil {
				return err
			}
			code, err := otp.GenerateTOTP(p.Secret, time.Now(), p.Digits, p.Period)
			if err != nil {
				return err
			}
			fmt.Println(code)
			return nil
		},
	}
}

func openAuthed() (*local.Store, *api.Client, *local.Session, error) {
	paths, err := config.DefaultPaths()
	if err != nil {
		return nil, nil, nil, err
	}
	st, err := local.New(paths.DBPath)
	if err != nil {
		return nil, nil, nil, err
	}
	sess, err := st.LoadSession()
	if err != nil {
		_ = st.Close()
		return nil, nil, nil, fmt.Errorf("not logged in; run register or login")
	}
	client := api.New(sess.ServerURL)
	client.SetToken(sess.Token)
	return st, client, sess, nil
}

func openUnlocked() (*local.Store, *api.Client, crypto.MasterKey, error) {
	st, client, sess, err := openAuthed()
	if err != nil {
		return nil, nil, nil, err
	}
	pass, err := promptSecret("Master password: ")
	if err != nil {
		_ = st.Close()
		return nil, nil, nil, err
	}
	key, err := vault.Unlock(sess, pass)
	if err != nil {
		_ = st.Close()
		return nil, nil, nil, err
	}
	return st, client, key, nil
}

func decryptAny(key crypto.MasterKey, it *local.LocalItem) (any, error) {
	switch it.Type {
	case domain.TypeLogin:
		var p domain.LoginPayload
		if err := vault.DecryptInto(key, it, &p); err != nil {
			return nil, err
		}
		return p, nil
	case domain.TypeText:
		var p domain.TextPayload
		if err := vault.DecryptInto(key, it, &p); err != nil {
			return nil, err
		}
		return p, nil
	case domain.TypeBinary:
		var p domain.BinaryPayload
		if err := vault.DecryptInto(key, it, &p); err != nil {
			return nil, err
		}
		return p, nil
	case domain.TypeCard:
		var p domain.CardPayload
		if err := vault.DecryptInto(key, it, &p); err != nil {
			return nil, err
		}
		return p, nil
	case domain.TypeOTP:
		var p domain.OTPPayload
		if err := vault.DecryptInto(key, it, &p); err != nil {
			return nil, err
		}
		return p, nil
	default:
		return nil, fmt.Errorf("unknown type")
	}
}

func prompt(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	return readLine()
}

func promptSecret(label string) (string, error) {
	fmt.Fprint(os.Stderr, label)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return readLine()
}

func readLine() (string, error) {
	var b strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				break
			}
			if buf[0] != '\r' {
				b.WriteByte(buf[0])
			}
		}
		if err != nil {
			if err == io.EOF && b.Len() > 0 {
				break
			}
			return "", err
		}
	}
	return strings.TrimSpace(b.String()), nil
}
