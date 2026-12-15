package desktop

import "testing"

func TestCheckServerHost(t *testing.T) {
	t.Parallel()

	allowed := []string{"", "  ", "localhost", "LOCALHOST", "127.0.0.1", "127.1.2.3", "::1", "[::1]"}
	for _, host := range allowed {
		if err := CheckServerHost(host); err != nil {
			t.Errorf("CheckServerHost(%q) = %v, want nil", host, err)
		}
	}

	refused := []string{"0.0.0.0", "::", "[::]", "192.168.1.5", "10.0.0.1", "example.com", "localhost.example.com", "127.0.0.1.example.com", "::ffff:192.168.1.5"}
	for _, host := range refused {
		if err := CheckServerHost(host); err == nil {
			t.Errorf("CheckServerHost(%q) = nil, want an error", host)
		}
	}
}
