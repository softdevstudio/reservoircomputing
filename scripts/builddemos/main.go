// Command builddemos turns demos/ into plain static files in dist/demos. It is
// called by scripts/build-demos.sh.
package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	reservoircomputing "github.com/softdevstudio/reservoircomputing"
)

type page struct{ File, Short, Title, Description, Body string }

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func fill(name, text string, data any) []byte {
	t, err := template.New(name).Parse(text)
	check(err)
	var b bytes.Buffer
	check(t.Execute(&b, data))
	return b.Bytes()
}

func main() {
	out := os.Args[1]
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join("demos", n))
		check(err)
		return string(b)
	}
	v := map[string]any{"Version": reservoircomputing.Version}
	for _, n := range []string{"shared.css", "shared.js", "worker.js"} {
		check(os.WriteFile(filepath.Join(out, n), fill(n, read(n), v), 0o644))
	}
	// The first line of each page is <!--Short|Title|Description-->.
	head := regexp.MustCompile(`^<!--(.*?)\|(.*?)\|(.*?)-->\n`)
	var pages []page
	for _, n := range []string{"index.html", "bucket.html", "inside.html", "chaos.html", "data.html"} {
		s := read(n)
		m := head.FindStringSubmatch(s)
		if m == nil {
			log.Fatalf("%s has no first line with its titles", n)
		}
		body := string(fill(n, strings.TrimPrefix(s, m[0]), v))
		pages = append(pages, page{n, m[1], m[2], m[3], body})
	}
	for _, p := range pages {
		b := fill("layout", read("layout.html"), map[string]any{"Version": reservoircomputing.Version, "Pages": pages,
			"File": p.File, "Title": p.Title, "Description": p.Description, "Body": p.Body})
		check(os.WriteFile(filepath.Join(out, p.File), b, 0o644))
	}
}
