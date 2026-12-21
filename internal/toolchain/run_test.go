package toolchain

import "testing"

func TestRunTests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		project Project
		tests   []string
		want    string
	}{
		{
			name:    "dotnet, dubbel en ongesorteerd",
			project: Project{Ecosystem: DotNet, Test: "dotnet test"},
			tests:   []string{"tests/B/OrderTests.cs", "tests/A/CartTests.cs", "tests/A/CartTests.cs"},
			want:    `dotnet test --filter "FullyQualifiedName~CartTests.|FullyQualifiedName~OrderTests."`,
		},
		{
			// Twee solutions: geen testcommando, dus ook geen filter.
			name:    "dotnet zonder testcommando",
			project: Project{Ecosystem: DotNet, Manifest: "A.sln"},
			tests:   []string{"tests/CartTests.cs"},
		},
		{
			name:    "dotnet met een vreemde naam",
			project: Project{Ecosystem: DotNet, Test: "dotnet test"},
			tests:   []string{"tests/Cart-Tests.cs", "tests/Cart Tests.cs"},
		},
		{
			name:    "maven met wrapper en modules",
			project: Project{Ecosystem: Maven, Test: "mvnw.cmd test"},
			tests:   []string{"shop/src/test/java/a/CartTest.java", "src/test/kotlin/OrderTest.kt", "src/main/java/NotATest.java"},
			want:    "mvnw.cmd test -Dtest=CartTest,OrderTest -Dsurefire.failIfNoSpecifiedTests=false",
		},
		{
			name:    "gradle per subproject",
			project: Project{Ecosystem: Gradle, Test: "./gradlew test"},
			tests: []string{
				"app/src/test/kotlin/x/CartTest.kt", "src/test/java/RootTest.java", "libs/core/src/test/java/CoreTest.java",
				"app/src/test/java/y/CartTest.java",
			},
			want: "./gradlew :app:test --tests CartTest :libs:core:test --tests CoreTest :test --tests RootTest",
		},
		{
			name:    "gradle buiten src/test",
			project: Project{Ecosystem: Gradle, Test: "gradle test"},
			tests:   []string{"app/test/CartTest.java"},
		},
		{
			name:    "pytest via uv",
			project: Project{Ecosystem: Python, Test: "uv run pytest"},
			tests:   []string{"tests/test_b.py", "tests/test_a.py", "tests/../x/test_c.py", "tests/test d.py"},
			want:    "uv run pytest tests/test_a.py tests/test_b.py",
		},
		{
			name:    "cargo alleen tests/ in de root",
			project: Project{Ecosystem: Rust, Test: "cargo test"},
			tests:   []string{"tests/cart.rs", "crates/x/tests/order.rs", "tests/common/mod.rs"},
			want:    "cargo test --test cart",
		},
		{
			name:    "go laat het aan het dossier",
			project: Project{Ecosystem: Go, Test: "go test ./..."},
			tests:   []string{"a_test.go"},
		},
		{
			name:    "niets",
			project: Project{Ecosystem: Python, Test: "python -m pytest"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.project.RunTests(tt.tests); got != tt.want {
				t.Errorf("RunTests = %q, wil %q", got, tt.want)
			}
		})
	}
}

func TestGradleTask(t *testing.T) {
	t.Parallel()

	for test, want := range map[string]string{
		"src/test/java/A.java":        ":test",
		"app/src/test/java/A.java":    ":app:test",
		"a/b/src/test/kotlin/A.kt":    ":a:b:test",
		"app/src/main/java/A.java":    "",
		"my app/src/test/java/A.java": "",
		"app/src/testFixtures/A.java": "",
	} {
		got, ok := gradleTask(test)
		if got != want || ok != (want != "") {
			t.Errorf("gradleTask(%s) = %q, %v, wil %q", test, got, ok, want)
		}
	}
}

func TestDetectFilesWithoutRead(t *testing.T) {
	t.Parallel()

	// Zonder Read telt alleen wat de namen zeggen.
	got := DetectFiles(Files{Names: map[string]bool{"package.json": true, "pytest.ini": true}}, false)
	want := []Project{{Ecosystem: Node, Manifest: "package.json"}, {Ecosystem: Python, Manifest: "pytest.ini", Test: "python -m pytest"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("DetectFiles = %+v, wil %+v", got, want)
	}
}
