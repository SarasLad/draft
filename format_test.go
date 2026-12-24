package main

import (
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	front := "---\ntitle: \"A\"\n---\n"
	in := front + "\nWhy Go\n\nI like it.\nThings:\n• fast\n• small\n\n$ go run .\n\n```\n• keep\n```\n"
	want := front + "\n## Why Go\n\nI like it.\nThings:\n\n- fast\n- small\n\n```bash\ngo run .\n```\n\n```\n• keep\n```\n"
	got := format(in)
	if got != want {
		t.Fatalf("got %q", got)
	}
	if again := format(got); again != got {
		t.Fatalf("not stable: %q", again)
	}
	// Ordinary prose must stay as it is.
	for _, body := range []string{"Thanks for reading!\n", "go to the store\n", "- one\n\n    more on one\n", "I moved to Pune.\n\nThe end.\n"} {
		if got := format(front + "\n" + body); !strings.HasSuffix(got, "\n"+body) {
			t.Errorf("changed %q to %q", body, got)
		}
	}
}