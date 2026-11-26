package git

import (
	"strings"
	"testing"
)

// Fuzz-tests voor de parsers van de uitvoer van git (roadmap 60). Vreemde bestandsnamen (spaties, regeleinden, tabs,
// NUL-scheidingstekens, geen geldige UTF-8) gaan hier het eerst mis, en een parser die daarop paniekt legt de hele app
// plat. Elk doel heeft een paar echte voorbeelden als zaad; `go test` draait alleen die zaden, zodat CI ze als gewone
// tests meeneemt. Zelf fuzzen:
//
//	go test ./internal/git -run '^$' -fuzz '^FuzzParseStatus$' -fuzztime 60s
//
// Wat een fuzz-run vindt, komt als bestand in testdata/fuzz/<doel>/ en draait daarna bij elke `go test`.

func fuzzBytes(f *testing.F, seeds []string, fn func(t *testing.T, data []byte)) {
	f.Helper()

	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(fn)
}

func fuzzString(f *testing.F, seeds []string, fn func(t *testing.T, text string)) {
	f.Helper()

	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(fn)
}

// weird zijn bestandsnamen waar parsers over struikelen.
const weird = "sp ace.txt\x00new\nline.txt\x00tab\tname.txt\x00\xff\xfe.bin\x00\"quoted\".txt\x00"

func FuzzParseStatus(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"# branch.oid 0123456789abcdef0123456789abcdef01234567\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +1 -2\x00" +
			"1 .M N... 100644 100644 100644 aaaa bbbb a b.txt\x002 R. N... 100644 100644 100644 aaaa bbbb R100 new name.txt\x00old name.txt\x00" +
			"? untracked.txt\x00u UU N... 100644 100644 100644 100644 h1 h2 h3 conflict.txt\x001 .M S.M. 160000 160000 160000 a b sub\x00",
		"# branch.head (detached)\x00# branch.oid (initial)\x00",
		"1 .M N... 100644 100644 100644 aaaa bbbb \x00",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 only-one-path\x00",
		"? " + weird,
	}, func(t *testing.T, data []byte) {
		status, err := ParseStatus(data)
		if err != nil {
			return
		}
		for _, file := range status.Files {
			if strings.ContainsRune(file.Path, 0) || strings.ContainsRune(file.OrigPath, 0) {
				t.Fatalf("a path contains NUL: %+v", file)
			}
		}
	})
}

func FuzzParseDiff(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"diff --git a/a.txt b/a.txt\nindex 1..2 100644\n--- a/a.txt\n+++ b/a.txt\n@@ -1,2 +1,3 @@\n x\n-y\n+z\n+w\n\\ No newline at end of file\n",
		"diff --git a/new file.txt b/new file.txt\nnew file mode 100644\nindex 0000000..1\n--- /dev/null\n+++ b/new file.txt\n@@ -0,0 +1 @@\n+hi\n",
		"diff --git a/a b/b\nsimilarity index 90%\nrename from a\nrename to b\n",
		"diff --git a/x.png b/x.png\nBinary files a/x.png and b/x.png differ\n",
		"diff --git \"a/q\\\"uote\" \"b/q\\\"uote\"\n--- \"a/q\\\"uote\"\n+++ \"b/q\\\"uote\"\n@@ -1 +1 @@\n-a\n+b\n",
		"@@ -1,3 +1,4 @@\n@@ -9 +9 @@\n",
		"diff --git a/s b/s\nSubproject commit abc\n",
	}, func(_ *testing.T, data []byte) {
		_, _ = ParseDiff(data)
	})
}

func FuzzParseHunkHeader(f *testing.F) {
	fuzzString(f, []string{"", "@@ -1,3 +1,4 @@", "@@ -1 +1 @@ func main()", "@@ -0,0 +1 @@", "@@ -99999999999999999999,1 +1 @@", "@@ - + @@", "@@@@"}, func(_ *testing.T, line string) {
		_, _ = parseHunkHeader(line)
	})
}

func FuzzParseBlame(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"0123456789abcdef0123456789abcdef01234567 1 1 2\nauthor Ann\nauthor-mail <a@b>\nauthor-time 1700000000\nauthor-tz +0100\nsummary msg\n" +
			"previous 89abcdef0123456789abcdef0123456789abcdef old.txt\nfilename a.txt\n\tfirst line\n" +
			"0123456789abcdef0123456789abcdef01234567 2 2\n\tsecond line\n",
		"boundary\nfilename x\n\t\n",
	}, func(_ *testing.T, data []byte) {
		_, _, _ = parseBlame(data)
	})
}

func FuzzParseBranches(f *testing.F) {
	fuzzBytes(f, []string{"", "refs/heads/main\x00abc\x00origin/main\x00ahead 1, behind 2\x00*\x00\n", "refs/remotes/origin/x\x00abc\x00\x00\x00 \x00\n"}, func(_ *testing.T, data []byte) {
		_, _ = parseBranches(data)
	})
}

func FuzzParseTrack(f *testing.F) {
	fuzzString(f, []string{"", "gone", "ahead 1", "ahead 1, behind 2", "behind x", "ahead", ", , ,", "ahead 99999999999999999999"}, func(_ *testing.T, track string) {
		_, _, _ = parseTrack(track)
	})
}

func FuzzParseBrowseEntry(f *testing.F) {
	f.Add("100644 blob abc\t123\tfile name.txt", "dir")
	f.Add("040000 tree abc\t-\tsub", "")
	f.Add("160000 commit abc\t-\tmod", "a/b")
	f.Add("garbage", "")
	f.Add("\t\t", "x")
	f.Fuzz(func(_ *testing.T, record, dir string) {
		_, _ = parseBrowseEntry(record, dir)
	})
}

func FuzzParseNameStatus(f *testing.F) {
	fuzzBytes(f, []string{"", "M\x00a.txt\x00A\x00b.txt\x00D\x00c.txt\x00R100\x00old\x00new\x00C75\x00a\x00b\x00T\x00t\x00", "R100\x00only-one\x00", "\x00\x00\x00", "M\x00" + weird}, func(_ *testing.T, data []byte) {
		_, _ = parseNameStatus(data)
	})
}

func FuzzParseCredential(f *testing.F) {
	fuzzBytes(f, []string{"", "protocol=https\nhost=example.com\nusername=a\npassword=b\n", "=\n==\nkey\n=value\n", "a=b\r\nc=d\r\n"}, func(t *testing.T, data []byte) {
		fields := parseCredential(data)
		for key := range fields {
			if strings.ContainsAny(key, "\n=") {
				t.Fatalf("a key contains a newline or =: %q", key)
			}
		}
	})
}

func FuzzParseGPGKeys(f *testing.F) {
	fuzzString(f, []string{
		"",
		"sec:u:255:22:ABCDEF0123456789:1700000000:::u:::scESC:::+:::23::0:\nfpr:::::::::0123456789ABCDEF0123456789ABCDEF01234567:\ngrp:::::::::GRIP:\n" +
			"uid:u::::1700000000::HASH::Ann Example <ann@example.com>::::::::::0:\n",
		"sec\nuid:::::::::\nfpr\n:::\n",
	}, func(_ *testing.T, output string) {
		_ = ParseGPGKeys(output)
	})
}

func FuzzParseGrepLine(f *testing.F) {
	fuzzBytes(f, []string{"", "a.txt\x0012\x00hello world", "a.txt:12:hello", "a\x00b\x00c\x00d", "\x00\x00", "name\x00-1\x00x", "name\x0099999999999999999999\x00x"}, func(_ *testing.T, line []byte) {
		_, _ = parseGrepLine(line)
	})
}

func FuzzParseTrackedFiles(f *testing.F) {
	fuzzBytes(f, []string{"", "100644 abc 0\tfile.txt\x00100755 def 0\tdir/run.sh\x00", "160000 abc 0\tsub\x00", "no-tab\x00\t\x00", "100644 abc 0\t" + weird}, func(_ *testing.T, data []byte) {
		_ = parseTrackedFiles(data)
	})
}

func FuzzParseLFSPointer(f *testing.F) {
	fuzzString(f, []string{
		"",
		"version https://git-lfs.github.com/spec/v1\noid sha256:4d7a214614ab2935c943f9e0ff69d22eadbb8f32b1258daaa5e2ca24d17e2393\nsize 12345\n",
		"version https://git-lfs.github.com/spec/v1\noid sha256:xyz\nsize -1\n",
		"oid\nsize\nversion\n",
		"version https://git-lfs.github.com/spec/v1\nsize 99999999999999999999\n",
	}, func(_ *testing.T, text string) {
		_, _ = ParseLFSPointer(text)
	})
}

func FuzzParseLineLog(f *testing.F) {
	fuzzBytes(f, []string{"", "\x1eabc\x1fAnn\x1f1700000000\x1fsubject\n\ndiff --git a/a b/a\n@@ -1 +1 @@\n-a\n+b\n", "\x1e\x1f\x1f\x1f\n", "garbage"}, func(_ *testing.T, data []byte) {
		_, _ = parseLineLog(data)
	})
}

func FuzzParseCommits(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"abc\x1fparent1 parent2\x1fAnn\x1fann@example.com\x1f1700000000\x1fBob\x1fbob@example.com\x1f1700000001\x1fHEAD -> main, tag: v1\x1fsubject\x1e",
		"\x1e\x1e\x1f\x1f",
		"abc\x1f\x1f\x1f\x1f0\x1f\x1f\x1f0\x1f\x1f\x1e",
	}, func(_ *testing.T, data []byte) {
		_, _ = parseCommits(data)
	})
}

func FuzzParseRefs(f *testing.F) {
	fuzzString(f, []string{"", "HEAD -> main, tag: v1, origin/main, origin/HEAD", "tag: ", ", , ,", "HEAD ->", "tag: a, tag: b", "grafted, replaced"}, func(_ *testing.T, decoration string) {
		_ = ParseRefs(decoration)
	})
}

func FuzzParseReflog(f *testing.F) {
	fuzzBytes(f, []string{"", "abc\x1fHEAD@{0}\x1fcommit: msg\x1f1700000000\x1e", "abc\x1fmain@{2026-11-21 10:00:00 +0100}\x1fcheckout: moving from a to b\x1f0\x1e", "\x1f\x1f\x1f\x1e"}, func(_ *testing.T, data []byte) {
		_, _ = parseReflog(data)
	})
}

func FuzzParseSelector(f *testing.F) {
	fuzzString(f, []string{"", "HEAD@{0}", "main@{2026-11-21 10:00:00 +0100}", "@{", "x@{}", "a@{99999999999999999999}", "HEAD@{1}@{2}"}, func(_ *testing.T, selector string) {
		_, _, _ = parseSelector(selector)
	})
}

func FuzzParseCommitSignature(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"tree abc\nparent def\nauthor A <a@b> 1700000000 +0100\ncommitter A <a@b> 1700000000 +0100\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n abc\n -----END PGP SIGNATURE-----\n\nmessage\n",
		"gpgsig \n \n",
		"gpgsig",
	}, func(_ *testing.T, object []byte) {
		_, _ = parseCommitSignature(object)
	})
}

func FuzzParseSnapshots(f *testing.F) {
	fuzzBytes(f, []string{"", "abc\x1f1700000000\x1fgit-client-mx snapshot: rebase\x1e", "\x1f\x1f\x1e"}, func(_ *testing.T, data []byte) {
		_, _ = parseSnapshots(data)
	})
}

func FuzzParseRawDiff(f *testing.F) {
	fuzzString(f, []string{
		"",
		":100644 100644 aaaa bbbb M\x00a.txt\x00:000000 100644 0000 bbbb A\x00new file.txt\x00:100644 000000 aaaa 0000 D\x00gone\x00:100644 100644 a b R100\x00old\x00new\x00",
		":100644 100644 a b M",
		":::\x00\x00",
	}, func(_ *testing.T, text string) {
		_, _ = parseRawDiff(text)
	})
}

func FuzzParseStashes(f *testing.F) {
	fuzzBytes(f, []string{"", "abc\x1fstash@{0}\x1fWIP on main: abc subject\x1f1700000000\x1e", "abc\x1fstash@{1}\x1fOn feature: message\x1f0\x1e", "\x1f\x1f\x1f\x1e"}, func(_ *testing.T, data []byte) {
		_, _ = parseStashes(data)
	})
}

func FuzzParseStashSubject(f *testing.F) {
	fuzzString(f, []string{"", "WIP on main: abc subject", "On feature: message", "On : ", "WIP on : ", "On", "autostash", "On a: b: c: d"}, func(_ *testing.T, subject string) {
		_, _, _ = parseStashSubject(subject)
	})
}

func FuzzParseBranchHeader(f *testing.F) {
	fuzzString(f, []string{"", "# branch.head main", "# branch.oid abc", "# branch.upstream origin/main", "# branch.ab +1 -2", "# branch.ab", "# branch.ab +x -y", "# branch.head", "# other x"}, func(_ *testing.T, record string) {
		var status Status

		_ = parseBranchHeader(&status, record)
	})
}

func FuzzParseProgress(f *testing.F) {
	fuzzString(f, []string{"", "Receiving objects:  45% (45/100), 1.2 MiB | 2.0 MiB/s", "remote: Compressing objects: 100% (5/5), done.", "Resolving deltas: 10% (1/10)", "%", "100%100%", "x: 99999999999999999999%"}, func(t *testing.T, line string) {
		if progress := ParseProgress(line); progress.Percent < -1 || progress.Percent > 100 {
			t.Fatalf("a percentage outside -1 to 100 in %+v", progress)
		}
	})
}

func FuzzScanLinesOrCarriageReturns(f *testing.F) {
	for _, seed := range []string{"", "a\nb", "a\rb", "a\r\nb\r\n", "\r", "\n\n"} {
		f.Add([]byte(seed), true)
		f.Add([]byte(seed), false)
	}
	f.Fuzz(func(t *testing.T, data []byte, atEOF bool) {
		advance, token, err := scanLinesOrCarriageReturns(data, atEOF)
		if err != nil || advance < 0 || advance > len(data) || len(token) > advance {
			t.Fatalf("advance %d, token %q, err %v for %q (atEOF %v)", advance, token, err, data, atEOF)
		}
	})
}

func FuzzParseTagVerification(f *testing.F) {
	f.Add("gpg: Good signature from \"Ann <a@b>\"\n", 0)
	f.Add("error: no signature found\n", 1)
	f.Add("Good \"git\" signature for a@b with ED25519 key SHA256:abc\n", 0)
	f.Add("", 0)
	f.Add("gpg: BAD signature", 1)
	f.Fuzz(func(_ *testing.T, output string, exitCode int) {
		_ = parseTagVerification(output, exitCode)
	})
}

func FuzzParseVersion(f *testing.F) {
	fuzzString(f, []string{"", "git version 2.43.0", "git version 2.47.1.windows.1", "git version 2.50.0-rc1", "git version", "git version 2", "git version a.b.c", "git version 99999999999999999999.1"}, func(t *testing.T, output string) {
		if version, err := ParseVersion(output); err == nil && version.Raw == "" {
			t.Fatalf("a version without Raw: %+v", version)
		}
	})
}

func FuzzParseWorktrees(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"worktree /repo\x00HEAD abc\x00branch refs/heads/main\x00\x00worktree /repo/.claude/worktrees/a\x00HEAD def\x00detached\x00locked reason\x00\x00",
		"worktree\x00\x00HEAD\x00\x00branch\x00",
		"worktree /with space/and\nnewline\x00bare\x00prunable gitdir file does not exist\x00\x00",
	}, func(_ *testing.T, data []byte) {
		_, _ = ParseWorktrees(data)
	})
}

func FuzzParseNumstat(f *testing.F) {
	fuzzBytes(f, []string{"", "1\t2\tfile.txt\x00-\t-\tbin.png\x000\t0\t\x00old\x00new\x00", "x\ty\tz\x00", "99999999999999999999\t1\tf\x00", "\t\t\x00", "1\t2\t" + weird}, func(_ *testing.T, data []byte) {
		_, _ = parseNumstat(data)
	})
}

// De drie fouten die fuzzen vond, als gewone tests: uitvoer die niet van git komt (of afgekapt is) geeft een fout en
// geen paniek.

func TestParseStatusRefusesAnUntrackedRecordWithoutAPath(t *testing.T) {
	t.Parallel()

	for _, record := range []string{"?", "? ", "?x", "?\x00"} {
		if _, err := ParseStatus([]byte(record)); err == nil {
			t.Errorf("%q must be refused", record)
		}
	}

	status, err := ParseStatus([]byte("? a b.txt\x00"))
	if err != nil || len(status.Files) != 1 || status.Files[0].Path != "a b.txt" {
		t.Errorf("a normal record = %+v, %v", status, err)
	}
}

func TestParseBlameRefusesAPropertyBeforeTheFirstHeader(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"boundary\n", "filename x\n\tline\n", "author Ann\n"} {
		if _, _, err := parseBlame([]byte(text)); err == nil {
			t.Errorf("%q must be refused", text)
		}
	}
}

func TestParseNumstatRefusesATruncatedRename(t *testing.T) {
	t.Parallel()

	// Een hernoeming heeft na de getallen nog twee paden; hier ontbreken ze, of het eerste getal is geen getal.
	for _, text := range []string{"\t\t\x00", "x\ty\t\x00", "1\t2\t\x00old\x00"} {
		if _, err := parseNumstat([]byte(text)); err == nil {
			t.Errorf("%q must be refused", text)
		}
	}

	stat, err := parseNumstat([]byte("1\t2\t\x00old\x00new\x003\t4\tb.txt\x00"))
	if err != nil || stat.Files != 2 || stat.Added != 4 || stat.Deleted != 6 {
		t.Errorf("a rename and a normal file = %+v, %v", stat, err)
	}
}

func TestParseStatusRefusesARecordWithoutATwoLetterCode(t *testing.T) {
	t.Parallel()

	// De XY-code is twee tekens; een lege of te korte code gaf een paniek bij het lezen van xy[0] en xy[1].
	for _, record := range []string{
		"1        0",
		"1 M N... 100644 100644 100644 aaaa bbbb file.txt",
		"2 M N... 100644 100644 100644 aaaa bbbb R100 new.txt\x00old.txt",
	} {
		if _, err := ParseStatus([]byte(record + "\x00")); err == nil {
			t.Errorf("%q must be refused", record)
		}
	}
}

func FuzzParseConfigList(f *testing.F) {
	fuzzBytes(f, []string{
		"",
		"global\x00file:/home/a/.gitconfig\x00user.name\nA B\x00local\x00file:.git/config\x00core.bare\x00",
		"command\x00command line:\x00x.y\n\x00",
		"system\x00file:C:/Program Files/Git/etc/gitconfig\x00a.b\nc\nd\x00",
		"a\x00b\x00",
		"a\x00b\x00\x00",
		"\x00\x00\x00\x00\x00\x00",
		"local\x00file:x\x00" + weird,
	}, func(_ *testing.T, data []byte) {
		for _, entry := range ParseConfigList(data) {
			_ = entry.File()
			_ = IsRiskyConfigKey(entry.Key)
		}
	})
}

func FuzzParseApplyNumstat(f *testing.F) {
	fuzzBytes(f, []string{"", "1\t2\tfile.txt\x00-\t-\tbin.png\x000\t0\t\x00old\x00new\x00", "0\t0\t\x00old\x00", "0\t0\t\x00", "x\ty\tz\x00", "1\t2\t" + weird}, func(_ *testing.T, data []byte) {
		_ = ParseApplyNumstat(data)
	})
}

func TestParseConfigListReadsScopeOriginKeyAndValue(t *testing.T) {
	t.Parallel()

	raw := "global\x00file:/home/a/.gitconfig\x00user.name\nA B\x00local\x00file:.git/config\x00core.bare\x00local\x00file:.git/config\x00a.b\nmet\nregeleinde\x00"
	got := ParseConfigList([]byte(raw))

	want := []ConfigSetting{
		{Scope: "global", Origin: "file:/home/a/.gitconfig", Key: "user.name", Value: "A B", HasValue: true},
		{Scope: "local", Origin: "file:.git/config", Key: "core.bare"},
		{Scope: "local", Origin: "file:.git/config", Key: "a.b", Value: "met\nregeleinde", HasValue: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got[0].File() != "/home/a/.gitconfig" {
		t.Errorf("File() = %q", got[0].File())
	}
}

func TestParseConfigListDropsATruncatedRecord(t *testing.T) {
	t.Parallel()

	if got := ParseConfigList([]byte("global\x00file:x\x00a.b\nc\x00local\x00file:y")); len(got) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestParseApplyNumstatReadsRenamesAndBinaries(t *testing.T) {
	t.Parallel()

	got := ParseApplyNumstat([]byte("1\t2\tsp ace.txt\x00-\t-\tbin.png\x000\t0\t\x00old.txt\x00new.txt\x00"))
	want := []ApplyFile{
		{Path: "sp ace.txt", Added: 1, Deleted: 2},
		{Path: "bin.png", Binary: true},
		{Path: "new.txt", OldPath: "old.txt"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("file %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestIsRiskyConfigKeyIncludesAliases(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"core.editor", "core.sshCommand", "credential.helper", "credential.https://x.helper", "diff.x.textconv", "alias.st", "Alias.ST"} {
		if !IsRiskyConfigKey(key) {
			t.Errorf("%s must be risky", key)
		}
	}
	for _, key := range []string{"user.name", "core.autocrlf", "remote.origin.url"} {
		if IsRiskyConfigKey(key) {
			t.Errorf("%s must not be risky", key)
		}
	}
}
