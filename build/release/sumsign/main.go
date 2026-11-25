// Command sumsign ondertekent SHA256SUMS voor de updater (internal/update), met ed25519.
//
//	go run ./build/release/sumsign -generate        maakt een sleutelpaar (base64) en drukt het af
//	go run ./build/release/sumsign SHA256SUMS       schrijft SHA256SUMS.sig naast het bestand
//
// De privésleutel komt uit UPDATE_SIGN_KEY (base64, het geheime secret van de release-workflow).
// De publieke sleutel gaat in de build: -X main.updateKey=<base64>.
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sumsign:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "-generate" {
		pub, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			return err
		}
		fmt.Println("UPDATE_SIGN_KEY (geheim, secret):", base64.StdEncoding.EncodeToString(private))
		fmt.Println("UPDATE_PUBLIC_KEY (openbaar, variabele):", base64.StdEncoding.EncodeToString(pub))

		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf("gebruik: sumsign -generate | sumsign <SHA256SUMS>")
	}

	raw, err := base64.StdEncoding.DecodeString(os.Getenv("UPDATE_SIGN_KEY"))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return fmt.Errorf("UPDATE_SIGN_KEY ontbreekt of is geen ed25519-privésleutel in base64")
	}
	sums, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}

	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(raw), sums))

	return os.WriteFile(args[0]+".sig", []byte(sig+"\n"), 0o644)
}
