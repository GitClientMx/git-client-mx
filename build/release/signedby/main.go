// Command signedby controleert wie een Windows-bestand (exe of installer) met Authenticode ondertekend heeft:
// de ondertekenaar moet een certificaat uit build/release/signing-certificate.txt zijn, en de handtekening moet
// een tijdstempel hebben, zodat hij ook na het verlopen van het certificaat geldig blijft.
//
//	go run ./build/release/signedby [-certificates <bestand>] <bestand>...
//
// Dit controleert niet of de handtekening wiskundig klopt of het certificaat vertrouwd is: dat doen
// `osslsigncode verify` (in de CI, build/release/fetch-signed.sh) en `signtool verify /pa` (op de laptop,
// build/release/windows.sh). Een handtekening van een ander geldig certificaat zou daar slagen; pas met deze
// controle erbij staat vast dat de kaart van het project het bestand ondertekend heeft.
//
// De handtekening staat in de PE-security-directory als PKCS#7 SignedData. De ondertekenaar is de enige
// SignerInfo; zijn certificaat is dat met dezelfde uitgever en hetzelfde serienummer in de certificaten van de
// handtekening. Dat certificaat moet in de lijst staan, met de SHA-256 van zijn DER.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"debug/pe"
	"encoding/asn1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
)

const (
	defaultCertificates = "build/release/signing-certificate.txt"
	// winCertTypePKCSSignedData is WIN_CERT_TYPE_PKCS_SIGNED_DATA: de handtekening is PKCS#7 SignedData.
	winCertTypePKCSSignedData = 0x0002
)

var (
	oidSignedData       = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidSpcIndirectData  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 4}
	oidRFC3161Timestamp = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 3, 3, 1}
	oidCounterSignature = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 6}

	errNoSignature     = errors.New("niet ondertekend")
	errNoTimestamp     = errors.New("de handtekening heeft geen tijdstempel")
	errUnknownSigner   = errors.New("ondertekend met een certificaat dat niet in de lijst staat")
	errNotAuthenticode = errors.New("de handtekening is geen Authenticode-handtekening")
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "signedby:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("signedby", flag.ContinueOnError)
	list := flags.String("certificates", defaultCertificates, "bestand met de toegestane certificaten")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("gebruik: signedby [-certificates <lijst>] <bestand> [<bestand> …]")
	}

	pins, err := readPins(*list)
	if err != nil {
		return err
	}

	failed := false
	for _, path := range flags.Args() {
		signer, err := checkFile(path, pins)
		if err != nil {
			fmt.Fprintf(out, "%s: %v\n", path, err)
			failed = true

			continue
		}
		fmt.Fprintf(out, "%s: ondertekend door %s, met tijdstempel\n", path, signer.Subject)
	}
	if failed {
		return errors.New("niet elk bestand is door een certificaat uit de lijst ondertekend")
	}

	return nil
}

// readPins leest de SHA-256-waarden (hex, het eerste veld van elke regel) uit de lijst van certificaten. Lege
// regels en regels die met # beginnen tellen niet.
func readPins(path string) (map[[sha256.Size]byte]bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	pins := map[[sha256.Size]byte]bool{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		raw, err := hex.DecodeString(strings.Fields(line)[0])
		if err != nil || len(raw) != sha256.Size {
			return nil, fmt.Errorf("%s: %q is geen SHA-256 in hex", path, strings.Fields(line)[0])
		}
		pins[[sha256.Size]byte(raw)] = true
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(pins) == 0 {
		return nil, fmt.Errorf("%s bevat geen certificaat", path)
	}

	return pins, nil
}

// checkFile geeft het certificaat van de ondertekenaar van het bestand, als dat in pins staat en de handtekening
// een tijdstempel heeft.
func checkFile(path string, pins map[[sha256.Size]byte]bool) (*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	der, err := signatureOf(data)
	if err != nil {
		return nil, err
	}

	return checkSignature(der, pins)
}

// signatureOf geeft de PKCS#7-handtekening uit de security-directory van een PE-bestand. Het adres daarin is,
// anders dan bij de andere directories, een positie in het bestand en geen RVA.
func signatureOf(data []byte) ([]byte, error) {
	file, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("geen Windows-programma: %w", err)
	}
	defer file.Close()

	var dirs []pe.DataDirectory
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		dirs = header.DataDirectory[:min(int(header.NumberOfRvaAndSizes), len(header.DataDirectory))]
	case *pe.OptionalHeader64:
		dirs = header.DataDirectory[:min(int(header.NumberOfRvaAndSizes), len(header.DataDirectory))]
	default:
		return nil, errors.New("geen optionele PE-kop")
	}
	if len(dirs) <= pe.IMAGE_DIRECTORY_ENTRY_SECURITY {
		return nil, errNoSignature
	}
	dir := dirs[pe.IMAGE_DIRECTORY_ENTRY_SECURITY]
	if dir.VirtualAddress == 0 || dir.Size == 0 {
		return nil, errNoSignature
	}

	start, end := uint64(dir.VirtualAddress), uint64(dir.VirtualAddress)+uint64(dir.Size)
	if end > uint64(len(data)) || dir.Size < 8 {
		return nil, errors.New("de security-directory valt buiten het bestand")
	}
	// WIN_CERTIFICATE: dwLength (inclusief deze kop van 8 bytes), wRevision, wCertificateType, bCertificate.
	entry := data[start:end]
	length := binary.LittleEndian.Uint32(entry[0:4])
	certType := binary.LittleEndian.Uint16(entry[6:8])
	if certType != winCertTypePKCSSignedData || length < 8 || uint64(length) > uint64(len(entry)) {
		return nil, errNotAuthenticode
	}

	return entry[8:length], nil
}

// contentInfo is een PKCS#7 ContentInfo. Content is de [0] EXPLICIT eromheen, ongetagd gelezen: encoding/asn1
// geeft bij een expliciet getagd RawValue ook de buitenste tag terug, en zo is dat in één keer duidelijk
// (inner haalt de inhoud eruit).
type contentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue
}

// inner geeft de inhoud binnen de [0] EXPLICIT van de ContentInfo.
func (c contentInfo) inner() ([]byte, error) {
	if c.Content.Class != asn1.ClassContextSpecific || c.Content.Tag != 0 || !c.Content.IsCompound {
		return nil, errNotAuthenticode
	}

	return c.Content.Bytes, nil
}

type signedData struct {
	Version          int
	DigestAlgorithms asn1.RawValue
	ContentInfo      contentInfo
	Certificates     asn1.RawValue `asn1:"optional,tag:0"`
	CRLs             asn1.RawValue `asn1:"optional,tag:1"`
	SignerInfos      []signerInfo  `asn1:"set"`
}

type issuerAndSerial struct {
	Issuer       asn1.RawValue
	SerialNumber *big.Int
}

type signerInfo struct {
	Version                   int
	IssuerAndSerialNumber     issuerAndSerial
	DigestAlgorithm           asn1.RawValue
	AuthenticatedAttributes   asn1.RawValue `asn1:"optional,tag:0"`
	DigestEncryptionAlgorithm asn1.RawValue
	EncryptedDigest           []byte
	UnauthenticatedAttributes asn1.RawValue `asn1:"optional,tag:1"`
}

type attribute struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue
}

// checkSignature zoekt de ondertekenaar van een Authenticode-handtekening (PKCS#7 SignedData in DER) en geeft zijn
// certificaat, als dat in pins staat en de handtekening een tijdstempel heeft.
func checkSignature(der []byte, pins map[[sha256.Size]byte]bool) (*x509.Certificate, error) {
	var outer contentInfo
	if rest, err := asn1.Unmarshal(der, &outer); err != nil || (len(rest) > 0 && !allZero(rest)) {
		return nil, errNotAuthenticode
	}
	if !outer.ContentType.Equal(oidSignedData) {
		return nil, errNotAuthenticode
	}
	content, err := outer.inner()
	if err != nil {
		return nil, err
	}
	var sd signedData
	if _, err := asn1.Unmarshal(content, &sd); err != nil {
		return nil, fmt.Errorf("%w: %w", errNotAuthenticode, err)
	}
	if !sd.ContentInfo.ContentType.Equal(oidSpcIndirectData) {
		return nil, errNotAuthenticode
	}
	// Authenticode kent precies één ondertekenaar; een tweede handtekening zit genest in de eerste.
	if len(sd.SignerInfos) != 1 {
		return nil, fmt.Errorf("%w: %d ondertekenaars", errNotAuthenticode, len(sd.SignerInfos))
	}
	signer := sd.SignerInfos[0]

	certs, err := x509.ParseCertificates(sd.Certificates.Bytes)
	if err != nil {
		return nil, fmt.Errorf("de certificaten in de handtekening: %w", err)
	}
	var cert *x509.Certificate
	for _, c := range certs {
		if bytes.Equal(c.RawIssuer, signer.IssuerAndSerialNumber.Issuer.FullBytes) &&
			c.SerialNumber.Cmp(signer.IssuerAndSerialNumber.SerialNumber) == 0 {
			cert = c

			break
		}
	}
	if cert == nil {
		return nil, errors.New("het certificaat van de ondertekenaar zit niet in de handtekening")
	}
	if !pins[sha256.Sum256(cert.Raw)] {
		return nil, fmt.Errorf("%w: %s (sha256 %x)", errUnknownSigner, cert.Subject, sha256.Sum256(cert.Raw))
	}

	timestamped, err := hasTimestamp(signer.UnauthenticatedAttributes.Bytes)
	if err != nil {
		return nil, err
	}
	if !timestamped {
		return nil, errNoTimestamp
	}

	return cert, nil
}

// hasTimestamp zegt of de niet-ondertekende attributen van de ondertekenaar een tijdstempel bevatten: RFC 3161
// (signtool /tr) of de oudere countersignature (signtool /t).
func hasTimestamp(attrs []byte) (bool, error) {
	for len(attrs) > 0 {
		var attr attribute
		rest, err := asn1.Unmarshal(attrs, &attr)
		if err != nil {
			return false, fmt.Errorf("de attributen van de handtekening: %w", err)
		}
		if attr.Type.Equal(oidRFC3161Timestamp) || attr.Type.Equal(oidCounterSignature) {
			return true, nil
		}
		attrs = rest
	}

	return false, nil
}

// allZero zegt of b alleen uit nullen bestaat: de handtekening in een WIN_CERTIFICATE wordt aangevuld tot een
// veelvoud van 8 bytes.
func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}

	return true
}
