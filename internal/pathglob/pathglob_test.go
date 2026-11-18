package pathglob

import (
	"errors"
	"testing"
)

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern string
		file    string
		want    bool
	}{
		// Een naam zonder / geldt op elk niveau.
		{"composer.lock", "composer.lock", true},
		{"composer.lock", "packages/api/composer.lock", true},
		{"composer.lock", "composer.json", false},
		{"composer.lock", "composer.lock.bak", false},
		{"*.lock", "yarn.lock", true},
		{"*.lock", "frontend/package-lock.json", false},
		{"*.lock", "deep/in/the/tree/Cargo.lock", true},

		// Met een / aan het begin of in het midden: vanaf de root.
		{"/composer.lock", "composer.lock", true},
		{"/composer.lock", "packages/composer.lock", false},
		{"database/migrations/*.php", "database/migrations/2024_01_01_users.php", true},
		{"database/migrations/*.php", "app/database/migrations/x.php", false},
		{"database/migrations/*.php", "database/migrations/old/x.php", false},

		// ** aan het eind: alles in de map, maar niet de map zelf.
		{"database/migrations/**", "database/migrations/2024_01_01_users.php", true},
		{"database/migrations/**", "database/migrations/old/x.php", true},
		{"database/migrations/**", "database/migrations", false},
		{"database/migrations/**", "database/seeders/x.php", false},
		{".github/**", ".github/workflows/ci.yml", true},
		{".forgejo/**", ".github/workflows/ci.yml", false},

		// ** aan het begin: in elke map.
		{"**/secrets.go", "secrets.go", true},
		{"**/secrets.go", "internal/auth/secrets.go", true},
		{"**/auth/**", "internal/auth/token.go", true},
		{"**/auth/**", "internal/oauth/token.go", false},

		// ** in het midden: nul of meer mappen.
		{"internal/**/security.go", "internal/security.go", true},
		{"internal/**/security.go", "internal/a/b/security.go", true},
		{"internal/**/security.go", "cmd/security.go", false},

		// Een patroon dat op een map past, geldt voor alles erin.
		{"database/migrations", "database/migrations/x.php", true},
		{"vendor", "vendor/laravel/framework/src/x.php", true},
		{"vendor", "src/vendor/x.php", true},
		// Met / aan het eind alleen op een map.
		{"vendor/", "vendor/x.php", true},
		{"vendor/", "vendor", false},
		{"build/", "app/build/out.js", true},

		// ? en klassen.
		{"v?.txt", "v1.txt", true},
		{"v?.txt", "v10.txt", false},
		{"[ab].txt", "a.txt", true},
		{"[!ab].txt", "a.txt", false},
		{"[!ab].txt", "c.txt", true},
		{"[^ab].txt", "c.txt", true},
		// * gaat niet over een /.
		{"src/*.ts", "src/app/main.ts", false},

		// Windows: \ in het patroon en in het pad.
		{`database\migrations\**`, "database/migrations/x.php", true},
		{"database/migrations/**", `database\migrations\x.php`, true},
		{`.github\`, `.github\workflows\ci.yml`, true},
		{`\composer.lock`, `sub\composer.lock`, false},

		// Hoofdletters tellen niet mee.
		{"Database/Migrations/**", "database/migrations/x.php", true},
		{"database/migrations/**", "Database/MIGRATIONS/X.php", true},
		{"COMPOSER.LOCK", "composer.lock", true},
		{"[A-Z].txt", "q.txt", true},

		// Wat er verder omheen kan staan.
		{"  composer.lock  ", "composer.lock", true},
		{"./composer.lock", "composer.lock", true},
		{"./composer.lock", "sub/composer.lock", false},
		{"database//migrations/**", "database/migrations/x.php", true},
		{"**/**/x.go", "a/x.go", true},
		{"composer.lock", "./composer.lock", true},
		{"composer.lock", "/composer.lock", true},
		{"**", "anything/at/all.txt", true},

		// Paden die niet in de repository liggen, passen nergens op.
		{"**", "../outside.txt", false},
		{"**", "", false},
		{"**", ".", false},
	}

	for _, tt := range tests {
		pattern, err := Compile(tt.pattern)
		if err != nil {
			t.Errorf("Compile(%q): %v", tt.pattern, err)

			continue
		}
		if got := pattern.Match(tt.file); got != tt.want {
			t.Errorf("Compile(%q).Match(%q) = %v, wil %v", tt.pattern, tt.file, got, tt.want)
		}
		if got := Match(tt.pattern, tt.file); got != tt.want {
			t.Errorf("Match(%q, %q) = %v, wil %v", tt.pattern, tt.file, got, tt.want)
		}
	}
}

func TestCompileRefuses(t *testing.T) {
	long := make([]byte, MaxLength+1)
	for i := range long {
		long[i] = 'a'
	}

	tests := []struct {
		pattern string
		want    error
	}{
		{"", ErrEmpty},
		{"   ", ErrEmpty},
		{"/", ErrEmpty},
		{"./", ErrEmpty},
		{`\\`, ErrEmpty},
		{string(long), ErrTooLong},
		{"!vendor/**", ErrNegation},
		{"[abc.txt", ErrBadPattern},
		{"a\tb", ErrBadPattern},
		{"../outside/**", ErrBadPattern},
		{"a/../../b", ErrBadPattern},
	}

	for _, tt := range tests {
		if _, err := Compile(tt.pattern); !errors.Is(err, tt.want) {
			t.Errorf("Compile(%q) = %v, wil %v", tt.pattern, err, tt.want)
		}
		if Match(tt.pattern, "a.txt") {
			t.Errorf("Match(%q) paste ergens op", tt.pattern)
		}
	}
}

func TestZeroPatternMatchesNothing(t *testing.T) {
	if (Pattern{}).Match("a.txt") {
		t.Error("de nulwaarde paste op a.txt")
	}
}
