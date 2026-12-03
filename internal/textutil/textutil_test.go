package textutil

import "testing"

func TestCutting(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ got, want string }{
		{Cut("héél lang", 4), "héél"},
		{Cut("kort", 4), "kort"},
		{Clip("héél lang", 4), "héél…"},
		{Clip("kort", 4), "kort"},
		// De grens valt midden in de é: dat teken gaat in zijn geheel weg.
		{ClipBytes("hé", 2), "h…"},
		{ClipBytes("kort", 4), "kort"},
		{Plural(1, "file", "files"), "file"},
		{Plural(0, "file", "files"), "files"},
	} {
		if test.got != test.want {
			t.Errorf("got %q, want %q", test.got, test.want)
		}
	}
}
