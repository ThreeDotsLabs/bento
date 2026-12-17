package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var npmLicences = map[string]bool{
	"MIT": true, "ISC": true, "BSD-2-Clause": true, "BSD-3-Clause": true,
	"Apache-2.0": true, "Unlicense": true, "0BSD": true,
}

const npmRule = "------------------------------------------------------------------------"

type lockFile struct {
	Packages map[string]struct {
		Version string `json:"version"`
		License string `json:"license"`
		Dev     bool   `json:"dev"`
	} `json:"packages"`
}

func writeNPM(w io.Writer, root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "package-lock.json"))
	if err != nil {
		return err
	}
	var lock lockFile
	if err := json.Unmarshal(raw, &lock); err != nil {
		return fmt.Errorf("package-lock.json: %w", err)
	}
	var keys []string
	for k, p := range lock.Packages {
		if k != "" && !p.Dev {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString("The npm packages of the Mermaid bundle bento embeds (mermaid.min.js.gz),\n" +
		"as package-lock.json installs them. Written by `make mermaid`\n" +
		"(cmd/notices npm): don't edit.\n")
	for _, k := range keys {
		p := lock.Packages[k]
		name := k[strings.LastIndex(k, "node_modules/")+len("node_modules/"):]
		files, found, err := legalFiles(filepath.Join(root, k))
		switch {
		case errors.Is(err, errNoLicence) && npmLicences[p.License]:
			entryUnder(&b, npmRule, name+" "+p.Version, p.License+", as its package.json says; the package carries no licence file.", nil)
			continue
		case err != nil:
			return fmt.Errorf("npm package %s: %w", name, err)
		}
		entryUnder(&b, npmRule, name+" "+p.Version, strings.Join(found, ", ")+".", files)
	}
	_, err = io.WriteString(w, b.String())
	return err
}
