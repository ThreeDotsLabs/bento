package provenance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang/snappy"
)

const githubAPI = "https://api.github.com"

func getJSON(ctx context.Context, g Getter, u string, v any) error {
	b, err := g.Get(ctx, u)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s isn't the JSON bento expects: %w", u, err)
	}
	return nil
}

func owner(ctx context.Context, g Getter, login string) (Owner, error) {
	var a struct {
		Login      string    `json:"login"`
		Name       string    `json:"name"`
		Type       string    `json:"type"`
		IsVerified bool      `json:"is_verified"`
		Blog       string    `json:"blog"`
		CreatedAt  time.Time `json:"created_at"`
		HTMLURL    string    `json:"html_url"`
	}
	err := getJSON(ctx, g, githubAPI+"/orgs/"+url.PathEscape(login), &a)
	if notFound(err) {
		err = getJSON(ctx, g, githubAPI+"/users/"+url.PathEscape(login), &a)
	}
	if err != nil {
		return Owner{}, fmt.Errorf("reading GitHub's account %s: %w", login, err)
	}
	return Owner{
		Login:        a.Login,
		Name:         a.Name,
		Organization: a.Type == "Organization",
		Verified:     a.Type == "Organization" && a.IsVerified,
		Domain:       domain(a.Blog),
		Since:        a.CreatedAt,
		URL:          a.HTMLURL,
	}, nil
}

func domain(site string) string {
	if site == "" {
		return ""
	}
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}
	u, err := url.Parse(site)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func repo(ctx context.Context, g Getter, o, r string) (Repo, error) {
	var a struct {
		FullName string `json:"full_name"`
		HTMLURL  string `json:"html_url"`
		License  *struct {
			SPDX string `json:"spdx_id"`
		} `json:"license"`
		Stars     int       `json:"stargazers_count"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := getJSON(ctx, g, githubAPI+"/repos/"+o+"/"+r, &a); err != nil {
		return Repo{}, fmt.Errorf("reading the repository %s/%s: %w", o, r, err)
	}
	out := Repo{FullName: a.FullName, URL: a.HTMLURL, Stars: a.Stars, Since: a.CreatedAt}
	if a.License != nil && a.License.SPDX != "NOASSERTION" {
		out.License = a.License.SPDX
	}
	return out, nil
}

func release(ctx context.Context, g Getter, o, r, tag string) (Release, error) {
	var a struct {
		TagName     string    `json:"tag_name"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Immutable   bool      `json:"immutable"`
		Prerelease  bool      `json:"prerelease"`
		Author      struct {
			Login string `json:"login"`
		} `json:"author"`
		Assets []struct {
			Name     string `json:"name"`
			Size     int64  `json:"size"`
			Digest   string `json:"digest"`
			URL      string `json:"browser_download_url"`
			Uploader struct {
				Login string `json:"login"`
			} `json:"uploader"`
		} `json:"assets"`
	}
	u := githubAPI + "/repos/" + o + "/" + r + "/releases/tags/" + url.PathEscape(tag)
	if err := getJSON(ctx, g, u, &a); err != nil {
		return Release{}, fmt.Errorf("reading release %s of %s/%s: %w", tag, o, r, err)
	}
	rel := Release{
		Tag:        a.TagName,
		URL:        a.HTMLURL,
		Published:  a.PublishedAt,
		Author:     a.Author.Login,
		Immutable:  a.Immutable,
		Prerelease: a.Prerelease,
	}
	for _, as := range a.Assets {
		rel.Assets = append(rel.Assets, Asset{
			Name:     as.Name,
			Size:     as.Size,
			Digest:   strings.TrimPrefix(as.Digest, "sha256:"),
			Uploader: as.Uploader.Login,
			URL:      as.URL,
		})
	}
	return rel, nil
}

func tagCommit(ctx context.Context, g Getter, o, r, tag string) (string, error) {
	type object struct {
		SHA  string `json:"sha"`
		Type string `json:"type"`
	}
	var ref struct {
		Object object `json:"object"`
	}
	base := githubAPI + "/repos/" + o + "/" + r + "/git/"
	if err := getJSON(ctx, g, base+"ref/tags/"+url.PathEscape(tag), &ref); err != nil {
		return "", fmt.Errorf("reading tag %s of %s/%s: %w", tag, o, r, err)
	}
	obj := ref.Object
	for range 3 {
		if obj.Type != "tag" {
			break
		}
		var t struct {
			Object object `json:"object"`
		}
		if err := getJSON(ctx, g, base+"tags/"+obj.SHA, &t); err != nil {
			return "", fmt.Errorf("reading tag %s of %s/%s: %w", tag, o, r, err)
		}
		obj = t.Object
	}
	if obj.Type != "commit" {
		return "", fmt.Errorf("tag %s of %s/%s points at a %s, not a commit", tag, o, r, obj.Type)
	}
	return obj.SHA, nil
}

func apart(ctx context.Context, g Getter, o, r, base, head string) (after, before int, err error) {
	var c struct {
		AheadBy  int `json:"ahead_by"`
		BehindBy int `json:"behind_by"`
	}
	u := githubAPI + "/repos/" + o + "/" + r + "/compare/" + base + "..." + head + "?per_page=1"
	if err := getJSON(ctx, g, u, &c); err != nil {
		return 0, 0, fmt.Errorf("comparing %s with %s in %s/%s: %w", short(base), short(head), o, r, err)
	}
	return c.AheadBy, c.BehindBy, nil
}

type commitInfo struct {
	SHA    string
	Author string
	Title  string
	Date   time.Time
	Signed bool
}

func commit(ctx context.Context, g Getter, o, r, ref string) (commitInfo, error) {
	var c struct {
		SHA    string `json:"sha"`
		Commit struct {
			Author struct {
				Name string    `json:"name"`
				Date time.Time `json:"date"`
			} `json:"author"`
			Message      string `json:"message"`
			Verification struct {
				Verified bool `json:"verified"`
			} `json:"verification"`
		} `json:"commit"`
	}
	u := githubAPI + "/repos/" + o + "/" + r + "/commits/" + url.PathEscape(ref)
	if err := getJSON(ctx, g, u, &c); err != nil {
		return commitInfo{}, fmt.Errorf("reading %s of %s/%s: %w", ref, o, r, err)
	}
	title, _, _ := strings.Cut(c.Commit.Message, "\n")
	return commitInfo{
		SHA:    c.SHA,
		Author: c.Commit.Author.Name,
		Title:  title,
		Date:   c.Commit.Author.Date,
		Signed: c.Commit.Verification.Verified,
	}, nil
}

func attestationBundles(ctx context.Context, g Getter, o, r, sha256Hex string) ([][]byte, error) {
	var a struct {
		Attestations []struct {
			Bundle    json.RawMessage `json:"bundle"`
			BundleURL string          `json:"bundle_url"`
		} `json:"attestations"`
	}
	u := githubAPI + "/repos/" + o + "/" + r + "/attestations/sha256:" + sha256Hex
	err := getJSON(ctx, g, u, &a)
	if notFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading GitHub's attestations of %s/%s: %w", o, r, err)
	}
	var out [][]byte
	for _, at := range a.Attestations {
		if len(at.Bundle) > 0 && string(at.Bundle) != "null" {
			out = append(out, at.Bundle)
			continue
		}
		sn, err := g.Get(ctx, at.BundleURL)
		if err != nil {
			return nil, fmt.Errorf("reading a GitHub attestation of %s/%s: %w", o, r, err)
		}
		n, err := snappy.DecodedLen(sn)
		if err == nil && n > maxBody {
			err = fmt.Errorf("it says %d bytes", n)
		}
		var b []byte
		if err == nil {
			b, err = snappy.Decode(nil, sn)
		}
		if err != nil {
			return nil, fmt.Errorf("a GitHub attestation of %s/%s doesn't decompress: %w", o, r, err)
		}
		out = append(out, b)
	}
	return out, nil
}

func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func ReleaseOf(ctx context.Context, g Getter, owner, repo, tag string) (Release, error) {
	if tag != "latest" {
		return release(ctx, g, owner, repo, tag)
	}
	var a struct {
		TagName string `json:"tag_name"`
	}
	if err := getJSON(ctx, g, githubAPI+"/repos/"+owner+"/"+repo+"/releases/latest", &a); err != nil {
		return Release{}, fmt.Errorf("reading the latest release of %s/%s: %w", owner, repo, err)
	}
	return release(ctx, g, owner, repo, a.TagName)
}
