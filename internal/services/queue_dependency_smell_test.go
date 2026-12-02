package services

import (
	"context"
	"slices"
	"testing"
)

func TestAddedDependencies(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file, before, after string
		want                []string
	}{
		{
			file:   "web/package.json",
			before: `{"dependencies": {"react": "1"}, "devDependencies": {"vite": "1"}}`,
			after:  `{"dependencies": {"react": "2", "left-pad": "^1.3.0", "vite": "1"}, "scripts": {"x": "y"}}`,
			want:   []string{"left-pad ^1.3.0"},
		},
		{file: "composer.json", before: `{}`, after: `{"require": {"php": "^8", "ext-json": "*", "acme/log": "1.0"}}`, want: []string{"acme/log 1.0"}},
		{
			file:   "go.mod",
			before: "module x\n\nrequire a.io/een v1.0.0\n",
			after:  "module x\n\nrequire (\n\ta.io/een v1.1.0\n\ta.io/twee v0.2.0\n\ta.io/drie v1.0.0 // indirect\n)\n",
			want:   []string{"a.io/twee v0.2.0"},
		},
		{file: "requirements-dev.txt", before: "Flask==1\n", after: "flask==2\n# uitleg\n-r other.txt\nrequests>=2 # http\n", want: []string{"requests >=2"}},
		{file: "package-lock.json", before: `{}`, after: `{"dependencies": {"a": "1"}}`},
		{file: "package.json", before: `{}`, after: `not json`},
	}

	for _, test := range cases {
		var got []string
		for _, smell := range addedDependencies(test.file, []byte(test.before), []byte(test.after)) {
			if smell.Kind != SmellDependency || smell.File != test.file || smell.Line == 0 {
				t.Errorf("%s: smell = %+v", test.file, smell)
			}
			got = append(got, smell.Pattern)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.file, got, test.want)
		}
	}
}

// Van een echte proef-merge: alleen wat de agent aan een bestaand en aan een nieuw manifest toevoegde.
func TestQueueListsNewDependencies(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.commit("package.json", `{"dependencies": {"react": "1"}}`)
	one := q.create("one")
	q.commitIn(one, "package.json", `{"dependencies": {"react": "1", "left-pad": "1"}}`)
	q.commitIn(one, "composer.json", `{"require": {"acme/log": "2"}}`)

	if err := q.queue.Enqueue(context.Background(), q.root, one); err != nil {
		t.Fatal(err)
	}
	list := q.waitFor("klaar", itemState("one", QueueReady))

	var got []string
	for _, smell := range itemOf(t, list, "one").Smells {
		got = append(got, string(smell.Kind)+" "+smell.File+" "+smell.Pattern)
	}
	slices.Sort(got)
	want := []string{"new-dependency composer.json acme/log 2", "new-dependency package.json left-pad 1"}
	if !slices.Equal(got, want) {
		t.Errorf("Smells = %q, want %q", got, want)
	}
}
