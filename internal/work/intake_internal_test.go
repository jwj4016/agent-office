package work

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A desk's folder suggestion is kept only inside the person's home folder.
func TestSuggestedFolder(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{
		"~/dev/workspace/villanote":                   filepath.Join(home, "dev", "workspace", "villanote"),
		filepath.Join(home, "dev", "x") + "/../villa": filepath.Join(home, "dev", "villa"),
		"":                     "",
		"~":                    "",
		"dev/villa":            "",
		"/etc/villa":           "",
		"~/../other/villanote": "",
	} {
		if got := suggestedFolder(in); got != want {
			t.Errorf("suggestedFolder(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDigestDocument(t *testing.T) {
	if got, whole := digestDocument("짧은 글", 100); got != "짧은 글" || !whole {
		t.Fatalf("short text = %q, %v", got, whole)
	}
	md := "# 제목\n" + strings.Repeat("본문입니다.\n", 200) + "## 뒤쪽 절\n끝"
	got, whole := digestDocument(md, 400)
	if whole || !strings.Contains(got, "## 뒤쪽 절") || !strings.Contains(got, "목차:") || !strings.Contains(got, "전체") || len(got) > 700 {
		t.Fatalf("markdown digest (%d bytes, whole=%v):\n%s", len(got), whole, got)
	}
	js := `{"title":"기준","items":[` + strings.Repeat(`{"id":"C-01"},`, 100) + `{"id":"C-99"}]}`
	got, whole = digestDocument(js, 300)
	if whole || !strings.Contains(got, "items (항목 101개)") || !strings.Contains(got, "title") {
		t.Fatalf("json digest (whole=%v):\n%s", whole, got)
	}
}
