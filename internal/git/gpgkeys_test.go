package git

import (
	"testing"
	"time"
)

func TestParseGPGKeys(t *testing.T) {
	t.Parallel()

	output := "sec:u:255:22:AAAA111122223333:1700000000:1800000000::u:::scESC:::+:::23::0:\n" +
		"fpr:::::::::0123456789ABCDEF0123456789ABCDEF01234567:\n" +
		"grp:::::::::AAAA:\n" +
		`uid:u::::1700000000::HASH::Jan Jansen (werk\x3a nieuw) <jan@example.org>::::::::::0:` + "\n" +
		"uid:u::::1700000001::HASH2::Jan <ander@example.org>::::::::::0:\n" +
		"ssb:u:255:18:BBBB111122223333:1700000000:::::e:::+:::23:\n" +
		"fpr:::::::::FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF:\n" +
		"sec:r:255:22:CCCC111122223333:1600000000:::::scESC:::+:::23::0:\n" +
		"fpr:::::::::1111111111111111111111111111111111111111:\n" +
		"uid:r::::1600000000::HASH3::Ingetrokken <weg@example.org>::::::::::0:\n" +
		"crs:u:255:1:DDDD:1650000000:::::::::\n" +
		"fpr:::::::::2222222222222222222222222222222222222222:\n" +
		"uid:::::::::CN=Piet,O=Test:\n"

	keys := ParseGPGKeys(output)
	if len(keys) != 2 {
		t.Fatalf("%d sleutels, want 2 (de ingetrokken telt niet): %+v", len(keys), keys)
	}

	first := keys[0]
	if first.Fingerprint != "0123456789ABCDEF0123456789ABCDEF01234567" {
		t.Errorf("de vingerafdruk van de hoofdsleutel, niet van de subsleutel: %q", first.Fingerprint)
	}
	if first.User != "Jan Jansen (werk: nieuw) <jan@example.org>" {
		t.Errorf("de eerste uid met ontsnapte dubbele punt: %q", first.User)
	}
	if !first.Created.Equal(time.Unix(1700000000, 0)) || !first.Expires.Equal(time.Unix(1800000000, 0)) {
		t.Errorf("created %v, expires %v", first.Created, first.Expires)
	}

	if second := keys[1]; second.Fingerprint != "2222222222222222222222222222222222222222" || second.User != "CN=Piet,O=Test" || !second.Expires.IsZero() {
		t.Errorf("X.509-sleutel: %+v", second)
	}

	if len(ParseGPGKeys("")) != 0 {
		t.Error("lege uitvoer geeft sleutels")
	}
}
