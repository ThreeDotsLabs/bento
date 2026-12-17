package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var kinds = []struct {
	name  string
	marks []string
}{
	{"Apache-2.0", []string{"apache license", "version 2.0"}},
	{"MIT", []string{"permission is hereby granted, free of charge"}},
	{"BSD", []string{"redistribution and use in source and binary forms"}},
	{"ISC", []string{"with or without fee is hereby granted"}},
	{"Unlicense", []string{"this is free and unencumbered software released into the public domain"}},
	{"MPL-2.0", []string{"mozilla public license version 2.0"}},
	{"CC-BY-SA-4.0", []string{"attribution-sharealike 4.0 international"}},
	{"CC-BY-4.0", []string{"creative commons attribution 4.0 international public license"}},
}

var (
	licenceName = regexp.MustCompile(`(?i)^(licen[cs]e|copying|unlicense)([-._].*)?$`)
	noticeName  = regexp.MustCompile(`(?i)^(notice|patents)([-._].*)?$`)
)

func kindsOf(text string) []string {
	flat := strings.ToLower(strings.Join(strings.Fields(text), " "))
	var out []string
	for _, k := range kinds {
		all := true
		for _, m := range k.marks {
			if !strings.Contains(flat, m) {
				all = false
				break
			}
		}
		if all {
			out = append(out, k.name)
		}
	}
	return out
}

var errNoLicence = errors.New("no licence file")

type legalFile struct {
	name, text string
}

func legalFiles(dir string) (files []legalFile, found []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	licences := 0
	for _, e := range entries {
		isLicence, isNotice := licenceName.MatchString(e.Name()), noticeName.MatchString(e.Name())
		if e.IsDir() || !isLicence && !isNotice {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, nil, err
		}
		text := string(raw)
		if isLicence {
			licences++
			ks := kindsOf(text)
			if len(ks) == 0 {
				return nil, nil, fmt.Errorf("%s: a licence bento doesn't know: read it, and add its kind to kinds in cmd/notices if bento may ship it", filepath.Join(dir, e.Name()))
			}
			for _, k := range ks {
				seen[k] = true
			}
		}
		files = append(files, legalFile{e.Name(), text})
	}
	if licences == 0 {
		return nil, nil, fmt.Errorf("%s: %w", dir, errNoLicence)
	}
	for k := range seen {
		found = append(found, k)
	}
	sort.Strings(found)
	return files, found, nil
}
