package desktop

import "testing"

func TestProtocolRegistered(t *testing.T) {
	// https heeft op elke Windows met een browser een app; dit protocol bestaat nergens.
	if !protocolRegistered("https") {
		t.Error("https hoort een app te hebben")
	}
	if protocolRegistered("git-client-mx-no-such-protocol") {
		t.Error("een onbekend protocol hoort geen app te hebben")
	}
}
