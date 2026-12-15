package desktop

import (
	"fmt"
	"net"
	"strings"
)

// ServerHostEnv is de omgevingsvariabele waarmee Wails het adres van de servermodus bepaalt.
const ServerHostEnv = "WAILS_SERVER_HOST"

// CheckServerHost weigert een adres voor de servermodus dat niet naar de eigen machine wijst.
// De servermodus biedt alle services aan (git, bestanden, terminals) zonder aanmelding; alleen
// loopback is dus veilig. Leeg betekent de standaard van Wails (localhost). Een andere naam dan
// localhost wordt geweigerd: wat die oplost, kan de DNS-server veranderen.
func CheckServerHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil
	}

	bare := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(bare, "localhost") {
		return nil
	}

	if ip := net.ParseIP(bare); ip != nil && ip.IsLoopback() {
		return nil
	}

	return fmt.Errorf("%s=%q is not a loopback address: server mode has no authentication, so it only listens on 127.0.0.1, ::1 or localhost", ServerHostEnv, host)
}
