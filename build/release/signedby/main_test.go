package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"debug/pe"
	"encoding/asn1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testCert maakt een zelfondertekend certificaat; meer is voor deze controle niet nodig, want de keten
// controleert osslsigncode of signtool.
func testCert(t *testing.T, name string, serial int64) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	return cert
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	der, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return der
}

func explicit(tag int, der []byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, IsCompound: true, Bytes: der}
}

// signature bouwt een Authenticode-achtige PKCS#7 SignedData: signer is de ondertekenaar, certs de certificaten
// in de handtekening en unauth de typen van de niet-ondertekende attributen. Digest en handtekening zijn nep.
func signature(t *testing.T, signer *x509.Certificate, certs []*x509.Certificate, unauth ...asn1.ObjectIdentifier) []byte {
	t.Helper()
	var bag []byte
	for _, c := range certs {
		bag = append(bag, c.Raw...)
	}
	algorithm := asn1.RawValue{FullBytes: mustMarshal(t, pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}})}
	info := signerInfo{
		Version: 1,
		IssuerAndSerialNumber: issuerAndSerial{
			Issuer:       asn1.RawValue{FullBytes: signer.RawIssuer},
			SerialNumber: signer.SerialNumber,
		},
		DigestAlgorithm:           algorithm,
		DigestEncryptionAlgorithm: algorithm,
		EncryptedDigest:           []byte{1, 2, 3},
	}
	if len(unauth) > 0 {
		var attrs []byte
		for _, oid := range unauth {
			attrs = append(attrs, mustMarshal(t, attribute{Type: oid, Values: asn1.RawValue{FullBytes: []byte{0x31, 0x00}}})...)
		}
		info.UnauthenticatedAttributes = asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 1, IsCompound: true, Bytes: attrs}
	}
	sd := signedData{
		Version:          1,
		DigestAlgorithms: asn1.RawValue{FullBytes: []byte{0x31, 0x00}},
		ContentInfo:      contentInfo{ContentType: oidSpcIndirectData, Content: explicit(0, []byte{0x30, 0x00})},
		Certificates:     asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: bag},
		SignerInfos:      []signerInfo{info},
	}

	return mustMarshal(t, contentInfo{ContentType: oidSignedData, Content: explicit(0, mustMarshal(t, sd))})
}

// peWith bouwt een minimaal 64-bits PE-bestand zonder secties. Met een handtekening (sig niet nil) staat die,
// zoals bij signtool, in een WIN_CERTIFICATE achteraan, aangevuld tot een veelvoud van 8 bytes.
func peWith(t *testing.T, sig []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	dos := make([]byte, 64)
	copy(dos, "MZ")
	binary.LittleEndian.PutUint32(dos[0x3c:], 64)
	buf.Write(dos)
	buf.WriteString("PE\x00\x00")

	optional := pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}
	header := pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, SizeOfOptionalHeader: uint16(binary.Size(optional))}
	certOffset := buf.Len() + binary.Size(header) + binary.Size(optional)

	var entry []byte
	if sig != nil {
		length := 8 + len(sig)
		padded := (length + 7) &^ 7
		entry = make([]byte, padded)
		binary.LittleEndian.PutUint32(entry[0:], uint32(length))
		binary.LittleEndian.PutUint16(entry[4:], 0x0200)
		binary.LittleEndian.PutUint16(entry[6:], winCertTypePKCSSignedData)
		copy(entry[8:], sig)
		optional.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY] = pe.DataDirectory{
			VirtualAddress: uint32(certOffset),
			Size:           uint32(padded),
		}
	}
	if err := binary.Write(&buf, binary.LittleEndian, header); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(&buf, binary.LittleEndian, optional); err != nil {
		t.Fatal(err)
	}
	buf.Write(entry)

	return buf.Bytes()
}

func pinsOf(certs ...*x509.Certificate) map[[sha256.Size]byte]bool {
	pins := map[[sha256.Size]byte]bool{}
	for _, c := range certs {
		pins[sha256.Sum256(c.Raw)] = true
	}

	return pins
}

func checkBytes(t *testing.T, data []byte, pins map[[sha256.Size]byte]bool) (*x509.Certificate, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	return checkFile(path, pins)
}

func TestOndertekendDoorVastgepindCertificaat(t *testing.T) {
	ours := testCert(t, "Open Source Developer Proef", 7)
	intermediate := testCert(t, "Tussen-CA", 8)
	data := peWith(t, signature(t, ours, []*x509.Certificate{intermediate, ours}, oidRFC3161Timestamp))

	signer, err := checkBytes(t, data, pinsOf(ours))
	if err != nil {
		t.Fatal(err)
	}
	if signer.Subject.CommonName != "Open Source Developer Proef" {
		t.Fatalf("ondertekenaar %q, verwacht het eigen certificaat", signer.Subject.CommonName)
	}
}

func TestOudeCountersignatureTeltAlsTijdstempel(t *testing.T) {
	ours := testCert(t, "Proef", 7)
	data := peWith(t, signature(t, ours, []*x509.Certificate{ours}, oidCounterSignature))

	if _, err := checkBytes(t, data, pinsOf(ours)); err != nil {
		t.Fatal(err)
	}
}

// Een ander geldig certificaat tekent en stopt het eigen certificaat er alleen bij: dat mag niet slagen.
func TestAnderCertificaatMetHetEigenErbijWordtAfgewezen(t *testing.T) {
	ours := testCert(t, "Eigen", 7)
	theirs := testCert(t, "Ander", 9)
	data := peWith(t, signature(t, theirs, []*x509.Certificate{ours, theirs}, oidRFC3161Timestamp))

	_, err := checkBytes(t, data, pinsOf(ours))
	if !errors.Is(err, errUnknownSigner) {
		t.Fatalf("verwacht errUnknownSigner, kreeg %v", err)
	}
}

func TestOndertekenaarZonderCertificaatInDeHandtekening(t *testing.T) {
	ours := testCert(t, "Eigen", 7)
	theirs := testCert(t, "Ander", 9)
	data := peWith(t, signature(t, theirs, []*x509.Certificate{ours}, oidRFC3161Timestamp))

	if _, err := checkBytes(t, data, pinsOf(ours)); err == nil {
		t.Fatal("een ondertekenaar zonder certificaat moet worden afgewezen")
	}
}

func TestZonderTijdstempelWordtAfgewezen(t *testing.T) {
	ours := testCert(t, "Eigen", 7)
	data := peWith(t, signature(t, ours, []*x509.Certificate{ours}))

	_, err := checkBytes(t, data, pinsOf(ours))
	if !errors.Is(err, errNoTimestamp) {
		t.Fatalf("verwacht errNoTimestamp, kreeg %v", err)
	}
}

func TestNietOndertekend(t *testing.T) {
	_, err := checkBytes(t, peWith(t, nil), pinsOf(testCert(t, "Eigen", 7)))
	if !errors.Is(err, errNoSignature) {
		t.Fatalf("verwacht errNoSignature, kreeg %v", err)
	}
}

func TestGeenProgramma(t *testing.T) {
	if _, err := checkBytes(t, []byte("geen exe"), pinsOf(testCert(t, "Eigen", 7))); err == nil {
		t.Fatal("een bestand zonder PE-kop moet worden afgewezen")
	}
}

func TestLijstVanCertificaten(t *testing.T) {
	ours := testCert(t, "Eigen", 7)
	sum := sha256.Sum256(ours.Raw)
	dir := t.TempDir()
	list := filepath.Join(dir, "certificaten.txt")
	content := "# uitleg\n\n" + hex.EncodeToString(sum[:]) + " abcdef 2027-12-09\n"
	if err := os.WriteFile(list, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "goed.exe")
	if err := os.WriteFile(good, peWith(t, signature(t, ours, []*x509.Certificate{ours}, oidRFC3161Timestamp)), 0o644); err != nil {
		t.Fatal(err)
	}
	unsigned := filepath.Join(dir, "kaal.exe")
	if err := os.WriteFile(unsigned, peWith(t, nil), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := run([]string{"-certificates", list, good}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ondertekend door CN=Eigen") {
		t.Fatalf("uitvoer noemt de ondertekenaar niet: %q", out.String())
	}

	out.Reset()
	if err := run([]string{"-certificates", list, good, unsigned}, &out); err == nil {
		t.Fatal("één niet-ondertekend bestand moet de hele controle laten falen")
	}
	if !strings.Contains(out.String(), "kaal.exe: niet ondertekend") {
		t.Fatalf("uitvoer noemt het kale bestand niet: %q", out.String())
	}

	if err := os.WriteFile(list, []byte("geen-hex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-certificates", list, good}, &out); err == nil {
		t.Fatal("een lijst met een ongeldige regel moet worden afgewezen")
	}
}
