package desktop

import "testing"

func TestIsUNC(t *testing.T) {
	t.Parallel()

	for dir, want := range map[string]bool{
		`\\server\share\repo`:   true,
		`\\wsl$\Ubuntu\home\me`: true,
		`//server/share/repo`:   true,
		`\\?\UNC\server\share`:  true,
		`C:\projects\repo`:      false,
		`\\?\C:\projects\repo`:  false,
		`/home/me/repo`:         false,
		`C:/projects/repo`:      false,
	} {
		if got := isUNC(dir); got != want {
			t.Errorf("isUNC(%q) = %v, wil %v", dir, got, want)
		}
	}
}
