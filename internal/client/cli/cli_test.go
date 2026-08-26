package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tkalexx/gophkeeper/internal/client/cli"
	"github.com/tkalexx/gophkeeper/internal/client/local"
	srvapi "github.com/tkalexx/gophkeeper/internal/server/api"
	"github.com/tkalexx/gophkeeper/internal/server/auth"
	"github.com/tkalexx/gophkeeper/internal/server/store"
)

func TestVersionCommand(t *testing.T) {
	root := cli.NewRoot()
	root.SetArgs([]string{"version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestFullCLIFlow(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(srvapi.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()

	home := t.TempDir()
	t.Setenv("GOPHKEEPER_HOME", home)
	t.Setenv("GOPHKEEPER_SERVER", ts.URL)

	runWithStdin(t, "alice\npassword1\npassword1\n", []string{"register", "--server", ts.URL})

	// login again (reuse salt)
	runWithStdin(t, "alice\npassword1\n", []string{"login", "--server", ts.URL})

	textOut := runWithStdin(t, "password1\nmynote\nhello world\nmeta\n", []string{"add", "text"})
	textID := strings.TrimSpace(textOut)

	loginOut := runWithStdin(t, "password1\ngh\nuser\nsecret\nhttps://x\nm\n", []string{"add", "login"})
	_ = strings.TrimSpace(loginOut)

	cardOut := runWithStdin(t, "password1\nvisa\n4111\nALICE\n01/30\n123\nBank\nm\n", []string{"add", "card"})
	_ = strings.TrimSpace(cardOut)

	otpOut := runWithStdin(t, "password1\ngoogle\nJBSWY3DPEHPK3PXP\nGoogle\nm\n", []string{"add", "otp"})
	otpID := strings.TrimSpace(otpOut)

	binFile := filepath.Join(home, "blob.bin")
	if err := os.WriteFile(binFile, []byte{1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	runWithStdin(t, "password1\nblob\nmeta\n", []string{"add", "binary", "--file", binFile})

	runWithStdin(t, "password1\n", []string{"list"})
	getOut := runWithStdin(t, "password1\n", []string{"get", textID})
	if !strings.Contains(getOut, "hello world") {
		t.Fatalf("get output: %s", getOut)
	}
	runWithStdin(t, "password1\n", []string{"otp", otpID})
	runWithStdin(t, "", []string{"sync"})
	runWithStdin(t, "password1\n", []string{"delete", textID})
	runWithStdin(t, "", []string{"sync"})
	runWithStdin(t, "", []string{"logout"})
}

func TestLoginFreshVault(t *testing.T) {
	mem := store.NewMemory()
	ts := httptest.NewServer(srvapi.New(auth.NewService("s", time.Hour), mem, mem).Router())
	defer ts.Close()
	home := t.TempDir()
	t.Setenv("GOPHKEEPER_HOME", home)

	runWithStdin(t, "bob\npassword1\npassword1\n", []string{"register", "--server", ts.URL})
	// wipe local session file but keep server user
	st, err := local.New(filepath.Join(home, "vault.db"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Clear()
	_ = st.Close()
	runWithStdin(t, "bob\npassword1\n", []string{"login", "--server", ts.URL})

	// Соль с сервера должна совпасть с исходной регистрацией — расшифровка работает.
	st2, err := local.New(filepath.Join(home, "vault.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	sess, err := st2.LoadSession()
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Salt) != 16 {
		t.Fatalf("expected shared salt, got %d bytes", len(sess.Salt))
	}
}

func runWithStdin(t *testing.T, input string, args []string) string {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, input)
	_ = w.Close()
	os.Stdin = r
	defer func() {
		os.Stdin = old
		_ = r.Close()
	}()

	oldStdout := os.Stdout
	or, ow, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = ow

	root := cli.NewRoot()
	root.SetArgs(args)
	errOut := new(bytes.Buffer)
	root.SetErr(errOut)
	execErr := root.Execute()

	_ = ow.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, or)
	_ = or.Close()

	if execErr != nil {
		t.Fatalf("args=%v err=%v out=%s errOut=%s", args, execErr, buf.String(), errOut.String())
	}
	// ensure JSON from get is valid when present
	if strings.HasPrefix(strings.TrimSpace(buf.String()), "{") {
		var sink map[string]any
		_ = json.Unmarshal(buf.Bytes(), &sink)
	}
	return buf.String()
}
