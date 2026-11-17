// Package sshkeys leest en maakt de SSH-sleutels van de gebruiker, in ~/.ssh.
//
// Een sleutel is een paar bestanden: de privésleutel ("id_ed25519") en de publieke sleutel
// ernaast ("id_ed25519.pub"). Het package leest de privésleutel alleen om te zien of hij een
// passphrase heeft; hij komt nooit verder dan dit package.
package sshkeys

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"
)

// ErrExists betekent dat er al een sleutel met die naam is; die wordt nooit overschreven.
var ErrExists = errors.New("sshkeys: a key with this name already exists")

// ErrInvalidName betekent dat de naam geen gewone bestandsnaam is.
var ErrInvalidName = errors.New("sshkeys: a key name may only contain letters, digits, '.', '_' and '-'")

// Key is één sleutel.
type Key struct {
	// Name is de bestandsnaam van de privésleutel, zoals "id_ed25519".
	Name string `json:"name"`
	// Type is het algoritme zoals in de publieke sleutel, zoals "ssh-ed25519" of "ssh-rsa".
	Type string `json:"type"`
	// Bits is de grootte bij RSA en ECDSA; 0 bij de rest.
	Bits int `json:"bits"`
	// Fingerprint is de SHA-256-vingerafdruk zoals GitHub en ssh-keygen hem tonen.
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
	// PublicKey is de regel uit het .pub-bestand, om bij een host te plakken.
	PublicKey string `json:"publicKey"`
	// HasPrivate: de privésleutel staat ernaast. Zonder werkt de sleutel niet om mee aan te melden.
	HasPrivate bool `json:"hasPrivate"`
	// Encrypted: de privésleutel heeft een passphrase.
	Encrypted bool `json:"encrypted"`
	// Default: ssh probeert deze sleutel vanzelf, zonder IdentityFile in de config.
	Default bool `json:"default"`
	// Hosts zijn de Host-patronen in ~/.ssh/config met deze sleutel als IdentityFile.
	Hosts []string `json:"hosts"`
}

// defaultNames zijn de sleutels die OpenSSH vanzelf probeert (ssh_config(5), IdentityFile).
var defaultNames = []string{"id_rsa", "id_ecdsa", "id_ecdsa_sk", "id_ed25519", "id_ed25519_sk", "id_xmss", "id_dsa"}

var validName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

// deviceName is een apparaatnaam van Windows, met of zonder extensie: "NUL", "con.txt", "COM1".
// Een bestand met zo'n naam is een apparaat: een privésleutel in NUL is weg, in CON staat hij op de
// console. Op elk platform geweigerd, zodat een map met sleutels ook op Windows te gebruiken is.
var deviceName = regexp.MustCompile(`(?i)^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)`)

// ValidName zegt of name een bruikbare naam voor een sleutel is: een gewone bestandsnaam zonder
// map, die niet op .pub of een punt eindigt (Windows haalt die weg) en geen apparaat is.
func ValidName(name string) bool {
	return validName.MatchString(name) && !strings.HasSuffix(strings.ToLower(name), ".pub") && !strings.HasSuffix(name, ".") && !deviceName.MatchString(name)
}

// Dir geeft de map met de sleutels van de gebruiker: ~/.ssh.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".ssh"), nil
}

// List geeft de sleutels in dir, op naam. Een .pub-bestand dat geen publieke sleutel is, valt weg.
// Een map die er niet is, heeft geen sleutels.
func List(dir string) ([]Key, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	hosts := configHosts(dir)

	var keys []Key
	for _, entry := range entries {
		name, isPub := strings.CutSuffix(entry.Name(), ".pub")
		if !isPub || entry.IsDir() || name == "" {
			continue
		}

		key, err := read(dir, name)
		if err != nil {
			continue
		}
		key.Hosts = hosts[normalize(filepath.Join(dir, name))]
		keys = append(keys, key)
	}

	slices.SortFunc(keys, func(a, b Key) int { return strings.Compare(a.Name, b.Name) })

	return keys, nil
}

// Generate maakt een nieuwe ed25519-sleutel in dir, met een passphrase als die niet leeg is. Een
// bestaande sleutel met dezelfde naam blijft staan: dan is de fout ErrExists.
func Generate(dir, name, comment string, passphrase []byte) (Key, error) {
	if !ValidName(name) {
		return Key{}, ErrInvalidName
	}
	if strings.ContainsAny(comment, "\r\n") {
		return Key{}, errors.New("sshkeys: the comment cannot contain a line break")
	}

	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Key{}, err
	}

	var block *pem.Block
	if len(passphrase) > 0 {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, comment, passphrase)
	} else {
		block, err = ssh.MarshalPrivateKey(private, comment)
	}
	if err != nil {
		return Key{}, err
	}

	sshPublic, err := ssh.NewPublicKey(public)
	if err != nil {
		return Key{}, err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPublic)))
	if comment != "" {
		line += " " + comment
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Key{}, err
	}

	privatePath := filepath.Join(dir, name)
	publicPath := privatePath + ".pub"
	// Ook een losse .pub zonder privésleutel blijft staan: die hoort bij iets anders.
	if _, err := os.Lstat(publicPath); err == nil {
		return Key{}, ErrExists
	}
	if err := writeNew(privatePath, pem.EncodeToMemory(block), 0o600); err != nil {
		return Key{}, err
	}
	if err := writeNew(publicPath, []byte(line+"\n"), 0o644); err != nil {
		_ = os.Remove(privatePath)
		return Key{}, err
	}

	return read(dir, name)
}

// Paths geeft de bestanden van sleutel name in dir: de privésleutel (als die er is) en de .pub.
func Paths(dir, name string) ([]string, error) {
	if !ValidName(name) {
		return nil, ErrInvalidName
	}

	publicPath := filepath.Join(dir, name+".pub")
	if _, err := os.Lstat(publicPath); err != nil {
		return nil, err
	}

	paths := []string{publicPath}
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		paths = append([]string{filepath.Join(dir, name)}, paths...)
	}

	return paths, nil
}

// writeNew schrijft een bestand dat er nog niet mag zijn.
func writeNew(path string, data []byte, perm os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if errors.Is(err, fs.ErrExist) {
		return ErrExists
	}
	if err != nil {
		return err
	}

	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}

	return file.Close()
}

// maxKeyFile is meer dan elke sleutel nodig heeft (een RSA-sleutel van 16384 bits is ~13 kB).
const maxKeyFile = 64 << 10

func read(dir, name string) (Key, error) {
	data, err := readLimited(filepath.Join(dir, name+".pub"))
	if err != nil {
		return Key{}, err
	}

	public, comment, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return Key{}, err
	}

	key := Key{
		Name:        name,
		Type:        public.Type(),
		Bits:        bits(public),
		Fingerprint: ssh.FingerprintSHA256(public),
		Comment:     comment,
		PublicKey:   strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0]),
		Default:     slices.Contains(defaultNames, name),
		Hosts:       []string{},
	}

	if private, err := readLimited(filepath.Join(dir, name)); err == nil {
		key.HasPrivate = true
		_, parseErr := ssh.ParseRawPrivateKey(private)
		var missing *ssh.PassphraseMissingError
		key.Encrypted = errors.As(parseErr, &missing)
	}

	return key, nil
}

func readLimited(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close() //nolint:errcheck // Alleen gelezen.

	data, err := io.ReadAll(io.LimitReader(file, maxKeyFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxKeyFile {
		return nil, fmt.Errorf("sshkeys: %s is too large for a key", filepath.Base(path))
	}

	return data, nil
}

func bits(public ssh.PublicKey) int {
	crypto, ok := public.(ssh.CryptoPublicKey)
	if !ok {
		return 0
	}

	switch key := crypto.CryptoPublicKey().(type) {
	case *rsa.PublicKey:
		return key.N.BitLen()
	case *ecdsa.PublicKey:
		return key.Curve.Params().BitSize
	default:
		return 0
	}
}

// configHosts leest uit dir/config welke Host-blokken welke IdentityFile gebruiken: per
// genormaliseerd pad de patronen. Include en Match volgt het niet; een Match-blok telt niet mee.
func configHosts(dir string) map[string][]string {
	data, err := readLimited(filepath.Join(dir, "config"))
	if err != nil {
		return nil
	}

	home := filepath.Dir(dir)
	if userHome, err := os.UserHomeDir(); err == nil {
		home = userHome
	}

	hosts := map[string][]string{}
	var current []string
	for _, line := range strings.Split(string(data), "\n") {
		keyword, value := configLine(line)
		switch keyword {
		case "host":
			current = strings.Fields(value)
		case "match":
			current = nil
		case "identityfile":
			if len(current) == 0 {
				continue
			}
			path := normalize(expandPath(unquote(value), home))
			for _, pattern := range current {
				if !slices.Contains(hosts[path], pattern) {
					hosts[path] = append(hosts[path], pattern)
				}
			}
		}
	}

	return hosts
}

// configLine splitst een regel uit ssh_config in sleutelwoord (klein) en waarde; "Key value" en
// "Key=value" mogen allebei.
func configLine(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", ""
	}

	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), ""
	}

	value := strings.TrimLeft(line[end:], " \t")
	value = strings.TrimPrefix(value, "=")

	return strings.ToLower(line[:end]), strings.TrimSpace(value)
}

func unquote(value string) string {
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		return value[1 : len(value)-1]
	}

	return value
}

// msysDrive is een pad zoals de ssh van Git for Windows het schrijft: /c/Users/…
var msysDrive = regexp.MustCompile(`^/([A-Za-z])/`)

// expandPath zet ~ en %d om naar de thuismap, zoals ssh dat bij IdentityFile doet.
func expandPath(path, home string) string {
	switch {
	case path == "~":
		path = home
	case strings.HasPrefix(path, "~/"), strings.HasPrefix(path, `~\`):
		path = filepath.Join(home, path[2:])
	case runtime.GOOS == "windows" && msysDrive.MatchString(path):
		path = path[1:2] + ":/" + path[3:]
	}

	return strings.ReplaceAll(path, "%d", home)
}

// normalize maakt paden vergelijkbaar; op Windows maakt hoofdletter of schuine streep niet uit.
func normalize(path string) string {
	path = filepath.Clean(filepath.FromSlash(path))
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}

	return path
}
