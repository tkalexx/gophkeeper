// Command gophkeeper — CLI-клиент GophKeeper.
package main

import (
	"fmt"
	"os"

	"github.com/tkalexx/gophkeeper/internal/client/cli"
)

func main() {
	if err := cli.NewRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
