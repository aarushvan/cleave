package main

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func BenchmarkStationary(b *testing.B) {
	const count = 8192
	pairs := make([]blockPair, count)
	for i := range pairs {
		pairs[i] = blockPair{a: i, b: (i + 3) % count, exact: i%8 != 0}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stationary(pairs)
	}
}

// The quadratic reference also checks the order in which ties are resolved.
func TestStationaryMatchesQuadraticReference(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 64; n++ {
		for sample := 0; sample < 20; sample++ {
			pairs := make([]blockPair, n)
			for i, b := range rng.Perm(n) {
				pairs[i] = blockPair{a: i, b: 2 * b, exact: rng.Intn(2) == 0}
			}
			weight, prev := make([]int, n), make([]int, n)
			best := -1
			for i, p := range pairs {
				w := n + 1
				if p.exact {
					w++
				}
				weight[i], prev[i] = w, -1
				for j := 0; j < i; j++ {
					if pairs[j].b < p.b && weight[j]+w > weight[i] {
						weight[i], prev[i] = weight[j]+w, j
					}
				}
				if best < 0 || weight[i] > weight[best] {
					best = i
				}
			}
			want := make([]bool, n)
			for best >= 0 {
				want[best] = true
				best = prev[best]
			}
			if got := stationary(pairs); !slices.Equal(got, want) {
				t.Fatalf("stationary(%+v) = %v, want %v", pairs, got, want)
			}
		}
	}
}

func TestMergeFinalLineEnding(t *testing.T) {
	for _, tc := range []struct {
		name, base, left, right, want string
	}{
		{"remove CRLF", "alpha\r\nbeta\r\n", "alpha\r\nbeta", "alpha\r\ngamma\r\n", "alpha\r\ngamma"},
		{"add CRLF", "alpha\r\nbeta", "alpha\r\nbeta\r\n", "alpha\r\ngamma", "alpha\r\ngamma\r\n"},
		{"keep CRLF", "alpha\r\n", "alpha\r\nbeta\r\n", "gamma\r\n", "gamma\r\nbeta\r\n"},
		{"add mixed terminators", "alpha", "alpha\r\n", "alpha\n", "alpha\r\n"},
		{"keep literal CR", "alpha", "alpha", "gamma\r", "gamma\r"},
		{"remove LF", "alpha\nbeta\n", "alpha\nbeta", "alpha\ngamma\n", "alpha\ngamma"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := MergeResult{Text: tc.want}
			for _, branches := range [][2]string{{tc.left, tc.right}, {tc.right, tc.left}} {
				if got := Merge3(tc.base, branches[0], branches[1], ""); got != want {
					t.Fatalf("merge = %+v, want %+v", got, want)
				}
			}
		})
	}
}

func TestMergeCLILineMode(t *testing.T) {
	base := "package p\nfunc sum() int { return add(1, 2) }\n"
	dir := t.TempDir()
	args := []string{"merge"}
	for i, text := range []string{base, strings.Replace(base, "1, 2", "10, 2", 1), strings.Replace(base, "1, 2", "1, 20", 1)} {
		path := filepath.Join(dir, []string{"base.go", "left.go", "right.go"}[i])
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		args = append(args, path)
	}
	var out, stderr bytes.Buffer
	if code := run(args, &out, &stderr, false); code != 0 || !strings.Contains(out.String(), "add(10, 20)") {
		t.Fatalf("structural merge code=%d stdout=%q stderr=%q", code, &out, &stderr)
	}
	out.Reset()
	if code := run(append(args, "--mode", "line"), &out, &stderr, false); code != 1 ||
		!strings.Contains(out.String(), "<<<<<<< left") || strings.Contains(out.String(), "add(10, 20)") {
		t.Fatalf("line merge code=%d stdout=%q stderr=%q", code, &out, &stderr)
	}
}

func TestMalformedGoUsesLineMerge(t *testing.T) {
	base := "add(1, 2)\n"
	left, right := "add(10, 2)\n", "add(1, 20)\n"
	got := Merge3(base, left, right, "go")
	if got.Conflicts != 1 || got != Merge3(base, left, right, "") {
		t.Fatalf("malformed Go merge = %+v", got)
	}
}
