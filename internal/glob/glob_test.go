package glob

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// readLines returns the lines of a testdata file that are not comments.
func readLines(t *testing.T, name string) []string {
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

// checkAgainstShell compares the dialect with the matches a shell found, as
// recorded by the gen_*_expected scripts in testdata.
func checkAgainstShell(t *testing.T, d Dialect, expected string, skip map[string]string) {
	names := readLines(t, "names.txt")
	for _, line := range readLines(t, expected) {
		fields := strings.SplitN(line, "\t", 2)
		pattern := fields[0]
		if reason, ok := skip[pattern]; ok {
			t.Logf("skipped %q: %s", pattern, reason)
			continue
		}
		want := []string{}
		if len(fields) == 2 && fields[1] != "" {
			want = strings.Split(fields[1], " ")
		}
		p, err := Compile(d, pattern)
		if !assert.Nil(t, err, pattern) {
			continue
		}
		got := []string{}
		for _, name := range names {
			if p.Match(name) {
				got = append(got, name)
			}
		}
		sort.Strings(want)
		assert.Equal(t, want, got, pattern)
	}
}

func TestZshCompletionPatternsCompile(t *testing.T) {
	for _, pattern := range readLines(t, "zsh_completion_patterns.txt") {
		_, err := Compile(Zsh, pattern)
		assert.Nil(t, err, pattern)
	}
}

func TestZshAgainstZsh(t *testing.T) {
	checkAgainstShell(t, Zsh, "zsh_expected.txt", map[string]string{
		// _path_files does not expand braces, so this pattern of _xournal
		// matches nothing in zsh; the dialect takes it as meant.
		"*.(#i){xoj,pdf}(-.)": "braces are alternatives in the dialect",
	})
}

func TestBashAgainstBash(t *testing.T) {
	checkAgainstShell(t, Bash, "bash_expected.txt", nil)
}

func match(t *testing.T, d Dialect, pattern string, yes []string, no []string) {
	t.Helper()
	p, err := Compile(d, pattern)
	if !assert.Nil(t, err, pattern) {
		return
	}
	for _, name := range yes {
		assert.True(t, p.Match(name), "%s %q should match %q", d, pattern, name)
	}
	for _, name := range no {
		assert.False(t, p.Match(name), "%s %q should not match %q", d, pattern, name)
	}
}

func TestZsh(t *testing.T) {
	match(t, Zsh, "*.(tex|dtx)(-.)", []string{"a.tex", "b.dtx"}, []string{"a.texi", "a.TEX", "a.tex(-.)"})
	match(t, Zsh, "(#i)*.zip", []string{"a.zip", "A.ZIP"}, []string{"a.zipx"})
	match(t, Zsh, "*.(#l)pdf", []string{"a.pdf", "a.PDF", "A.PdF"}, nil)
	match(t, Zsh, "*.(#l)PDF", []string{"a.PDF"}, []string{"a.pdf"})
	match(t, Zsh, "(#i)a(#I)b", []string{"Ab", "ab"}, []string{"aB"})
	match(t, Zsh, "((#i)a)b", []string{"Ab"}, []string{"AB"})
	match(t, Zsh, "^*.o", []string{"a.c", "o"}, []string{"a.o"})
	match(t, Zsh, "*~*.o", []string{"a.c"}, []string{"a.o"})
	match(t, Zsh, "*.c~test*", []string{"a.c"}, []string{"test.c", "a.h"})
	match(t, Zsh, "a(^b)c", []string{"axc", "ac"}, []string{"abc"})
	match(t, Zsh, "x#", []string{"", "x", "xxx"}, []string{"y"})
	match(t, Zsh, "x##", []string{"x", "xxx"}, []string{""})
	match(t, Zsh, "(ab)##", []string{"ab", "abab"}, []string{"aba", ""})
	match(t, Zsh, "a(#c2)", []string{"aa"}, []string{"a", "aaa"})
	match(t, Zsh, "a(#c1,2)", []string{"a", "aa"}, []string{"", "aaa"})
	match(t, Zsh, "a(#c2,)", []string{"aa", "aaaa"}, []string{"a"})
	match(t, Zsh, "<1-10>.txt", []string{"1.txt", "10.txt", "007.txt"}, []string{"0.txt", "11.txt", ".txt"})
	match(t, Zsh, "<->", []string{"0", "123456789012345678901234567890"}, []string{"", "1a"})
	match(t, Zsh, "<5->", []string{"5", "50"}, []string{"4"})
	match(t, Zsh, "<-5>", []string{"0", "5"}, []string{"6"})
	match(t, Zsh, "a<b", []string{"a<b"}, nil)
	match(t, Zsh, "[^a-c]*", []string{"d"}, []string{"a"})
	match(t, Zsh, "[!a-c]*", []string{"d"}, []string{"a"})
	match(t, Zsh, "[[:digit:]x]", []string{"1", "x"}, []string{"a"})
	match(t, Zsh, "(#s)a*(#e)", []string{"abc"}, []string{"bac"})
	match(t, Zsh, "(#b)(*).c", []string{"a.c"}, nil)
	match(t, Zsh, "*.c *.h", []string{"a.c", "a.h"}, []string{"a.o", "a.c h"})
	match(t, Zsh, `a\ b`, []string{"a b"}, []string{"a"})
	match(t, Zsh, `\*`, []string{"*"}, []string{"a"})
	match(t, Zsh, "*.{c,h}", []string{"a.c", "a.h"}, []string{"a.{c,h}"})
	match(t, Zsh, "{1..3}", []string{"1", "2", "3"}, []string{"4"})
	match(t, Zsh, "{a}", []string{"{a}"}, []string{"a"})
	match(t, Zsh, "**", []string{"a"}, nil)
	match(t, Zsh, "*.json(#q-.)", []string{"a.json"}, nil)
	match(t, Zsh, "*.conf(-.:r)", []string{"a.conf"}, nil)
	match(t, Zsh, "(foo)", []string{"foo"}, nil)
	match(t, Zsh, "*(#qD)(#i)x", nil, nil)

	for _, bad := range []string{"(#a1)foo", "a(b", "[ab", "(#z)", "[[:nope:]]", "a(#c3,1)"} {
		_, err := Compile(Zsh, bad)
		assert.NotNil(t, err, bad)
	}
}

func TestStripZshQualifiers(t *testing.T) {
	for pattern, want := range map[string]string{
		"*.tex(-.)":            "*.tex",
		"*.json(#q-.)":         "*.json",
		"*.conf(-.:r)":         "*.conf",
		"*(-.)(#q.)":           "*",
		"*.py(|c|o)(-.)":       "*.py(|c|o)",
		"*.info(|.gz|.bz2)":    "*.info(|.gz|.bz2)",
		"*.(#i)":               "*.(#i)",
		"(foo)":                "(foo)",
		`*\(-.\)`:              `*\(-.\)`,
		"*[()](-.)":            "*[()]",
		"*~(*/|)CVS(/)":        "*~(*/|)CVS",
		"*(e:_svn_conflicts:)": "*",
	} {
		assert.Equal(t, want, stripZshQualifiers(pattern), pattern)
	}
}

func TestBash(t *testing.T) {
	match(t, Bash, "*.@(xls|xlsx)", []string{"a.xls", "a.xlsx"}, []string{"a.xl"})
	match(t, Bash, "!(*.o)", []string{"a.c"}, []string{"a.o"})
	match(t, Bash, "*.!(gz)", []string{"a.c", "a.tar.gz"}, []string{"a.gz"})
	match(t, Bash, "(a|b)", []string{"(a|b)"}, []string{"a"})
	match(t, Bash, "[ab", []string{"[ab"}, []string{"a"})
	match(t, Bash, "a~b", []string{"a~b"}, nil)
	match(t, Bash, "^a", []string{"^a"}, []string{"b"})
	match(t, Bash, "{01..03}", []string{"01", "03"}, []string{"1"})
	match(t, Bash, "{3..1}", []string{"1", "2", "3"}, nil)
	match(t, Bash, "{1..9..4}", []string{"1", "5", "9"}, []string{"2"})
	match(t, Bash, "{c..a}", []string{"a", "b", "c"}, nil)

	_, err := Compile(Bash, "@(a")
	assert.NotNil(t, err)
	_, err = Compile(Bash, "{1..100000}")
	assert.NotNil(t, err)
}

func TestFish(t *testing.T) {
	match(t, Fish, "*.xlsx", []string{"a.xlsx"}, []string{"a.xls"})
	match(t, Fish, "*.{xls,xlsx}", []string{"a.xls", "a.xlsx"}, []string{"a.x"})
	match(t, Fish, "**.c", []string{"a.c"}, nil)
	match(t, Fish, "file.?", []string{"file.c"}, []string{"file.cc"})
	match(t, Fish, "[ab]", []string{"[ab]"}, []string{"a"})
	match(t, Fish, "@(a)", []string{"@(a)"}, []string{"a"})
	match(t, Fish, "{1..3}", []string{"{1..3}"}, []string{"1"})
	match(t, Fish, `\*`, []string{"*"}, []string{"a"})
}

func TestGo(t *testing.T) {
	match(t, Go, "*.pdf", []string{"a.pdf"}, []string{"a.PDF"})
	match(t, Go, "[a-c]", []string{"b"}, []string{"d"})
	match(t, Go, "{a,b}", []string{"{a,b}"}, []string{"a"})
	_, err := Compile(Go, "[")
	assert.NotNil(t, err)
}

func TestLiteral(t *testing.T) {
	for _, c := range []struct {
		d       Dialect
		pattern string
		literal bool
		lit     string
	}{
		{Go, "foo", true, "foo"},
		{Go, "foo*", false, ""},
		{Zsh, "foo", true, "foo"},
		{Zsh, `foo\*`, true, "foo*"},
		{Zsh, "foo(-.)", true, "foo"},
		{Zsh, "(#i)foo", false, ""},
		{Zsh, "(#i)123", true, "123"},
		{Zsh, "a|b", false, ""},
		{Zsh, "x#", false, ""},
		{Bash, "a(b)", true, "a(b)"},
		{Bash, "a{b}", true, "a{b}"},
		{Bash, "a{b,c}", false, ""},
		{Fish, "[a]", true, "[a]"},
	} {
		p, err := Compile(c.d, c.pattern)
		if !assert.Nil(t, err, c.pattern) {
			continue
		}
		assert.Equal(t, c.literal, p.IsLiteral(), "%s %q", c.d, c.pattern)
		if c.literal {
			assert.Equal(t, c.lit, p.Literal(), "%s %q", c.d, c.pattern)
		}
		assert.Equal(t, c.literal, !HasWildcard(c.d, c.pattern), "%s %q", c.d, c.pattern)
	}
	assert.False(t, HasWildcard(Zsh, "a(b"))
	assert.True(t, HasWildcard(Go, "a["))
}

func TestSplitPath(t *testing.T) {
	assert.Equal(t, []string{"a", "b", "*.c"}, SplitPath(Go, "a/b/*.c"))
	assert.Equal(t, []string{"a", "(b/c|d)"}, SplitPath(Zsh, "./a//(b/c|d)"))
	assert.Equal(t, []string{"..", "{x/y,z}"}, SplitPath(Bash, "../{x/y,z}"))
	assert.Equal(t, []string{"a", "[/]"}, SplitPath(Zsh, "a/[/]"))
	assert.Equal(t, []string{`a\/b`}, SplitPath(Zsh, `a\/b`))
}

func TestParseDialect(t *testing.T) {
	for name, want := range map[string]Dialect{"": Go, "go": Go, "zsh": Zsh, "Bash": Bash, "fish": Fish} {
		d, err := ParseDialect(name)
		assert.Nil(t, err)
		assert.Equal(t, want, d)
	}
	_, err := ParseDialect("tcsh")
	assert.NotNil(t, err)
}
