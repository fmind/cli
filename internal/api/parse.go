package api

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/textguard"
)

var documents = map[string]string{
	"profile": "portfolio document",
	"news":    "news archive",
}

// ProfileSection selects which /api/profile sections to validate and decode.
type ProfileSection uint32

const (
	// SectionMetadata selects metadata.
	SectionMetadata ProfileSection = 1 << iota
	// SectionBiography selects biography.
	SectionBiography
	// SectionExpertise selects expertise.
	SectionExpertise
	// SectionExperience selects experience.
	SectionExperience
	// SectionLeadership selects leadership.
	SectionLeadership
	// SectionCertifications selects certifications.
	SectionCertifications
	// SectionSpecializations selects specializations.
	SectionSpecializations
	// SectionThesis selects thesis.
	SectionThesis
	// SectionPapers selects papers.
	SectionPapers
	// SectionOpenSource selects open_source.
	SectionOpenSource
	// SectionYoutubeSeries selects youtube_series.
	SectionYoutubeSeries
	// SectionSitePages selects site_pages.
	SectionSitePages
	// SectionArticles selects articles.
	SectionArticles
	// SectionServices selects services.
	SectionServices
	// SectionTags selects tags.
	SectionTags
	// SectionAll selects every /api/profile section.
	SectionAll = (1 << iota) - 1
)

func invalidErr(path string) error {
	name := path
	if i := strings.IndexAny(name, ".["); i >= 0 {
		name = name[:i]
	}
	return errs.Runtime(fmt.Sprintf("the %s endpoint returned an invalid %s at %s", name, documents[name], path))
}

// validateJSON streams payload with jsontext.Decoder to enforce valid UTF-8, a single JSON object,
// nesting depth <= MaxDepth, and finite JSON numbers without allocating a generic map tree.
func validateJSON(payload []byte, name string) error {
	if !utf8.Valid(payload) {
		return errs.Runtime(fmt.Sprintf("the %s endpoint did not return JSON", name))
	}
	dec := jsontext.NewDecoder(bytes.NewReader(payload))
	first := true
	var rootKind jsontext.Kind
	depth := 0
	for {
		tok, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			if first {
				return errs.Runtime(fmt.Sprintf("the %s endpoint did not return JSON", name))
			}
			if rootKind != '{' {
				return invalidErr(name)
			}
			return nil
		}
		if err != nil {
			return errs.Runtime(fmt.Sprintf("the %s endpoint did not return JSON", name))
		}
		kind := tok.Kind()
		if first {
			first = false
			rootKind = kind
		} else if depth == 0 {
			return errs.Runtime(fmt.Sprintf("the %s endpoint did not return JSON", name))
		}
		switch kind {
		case '{', '[':
			depth++
			if depth > MaxDepth {
				return errs.Runtime(fmt.Sprintf("the %s endpoint returned a %s nested over %d levels", name, documents[name], MaxDepth))
			}
		case '}', ']':
			depth--
		case '0':
			f, parseErr := strconv.ParseFloat(tok.String(), 64)
			if math.IsNaN(f) || math.IsInf(f, 0) || (parseErr != nil && !errors.Is(parseErr, strconv.ErrRange)) {
				return errs.Runtime(fmt.Sprintf("the %s endpoint returned a non-finite number", name))
			}
		default:
		}
	}
}

// decodeObjectRaw splits a JSON object into its top-level key -> raw value map.
func decodeObjectRaw(raw jsontext.Value, path string) (map[string]jsontext.Value, error) {
	if raw.Kind() != '{' {
		return nil, invalidErr(path)
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, invalidErr(path)
	}
	return obj, nil
}

func requireField(obj map[string]jsontext.Value, path, key string) (jsontext.Value, error) {
	val, ok := obj[key]
	if !ok || len(val) == 0 || val.Kind() == 'n' {
		return nil, invalidErr(path + "." + key)
	}
	return val, nil
}

func requireFields(obj map[string]jsontext.Value, path string, keys ...string) error {
	for _, key := range keys {
		if _, err := requireField(obj, path, key); err != nil {
			return err
		}
	}
	return nil
}

func checkFieldControl(path, key, value string) error {
	if textguard.HasControlChars(value) {
		return errs.Runtime("the website returned terminal control characters at " + path + "." + key)
	}
	return nil
}

func decodeStringSlice(raw jsontext.Value, path string) ([]string, error) {
	if raw.Kind() != '[' {
		return nil, invalidErr(path)
	}
	var elems []jsontext.Value
	if err := json.Unmarshal(raw, &elems); err != nil {
		return nil, invalidErr(path)
	}
	out := make([]string, len(elems))
	for i, el := range elems {
		if el.Kind() != '"' {
			return nil, invalidErr(fmt.Sprintf("%s[%d]", path, i))
		}
		var s string
		if err := json.Unmarshal(el, &s); err != nil {
			return nil, invalidErr(fmt.Sprintf("%s[%d]", path, i))
		}
		if textguard.HasControlChars(s) {
			return nil, errs.Runtime(fmt.Sprintf("the website returned terminal control characters at %s[%d]", path, i))
		}
		out[i] = s
	}
	return out, nil
}

func decodeTypedObject[T any](raw jsontext.Value, path string, required []string, validate func(T, map[string]jsontext.Value, string) error) (T, error) {
	var zero T
	obj, err := decodeObjectRaw(raw, path)
	if err != nil {
		return zero, err
	}
	if err := requireFields(obj, path, required...); err != nil {
		return zero, err
	}
	var dst T
	if err := json.Unmarshal(raw, &dst); err != nil {
		return zero, invalidErr(path)
	}
	if err := validate(dst, obj, path); err != nil {
		return zero, err
	}
	return dst, nil
}

func decodeTypedSlice[T any](raw jsontext.Value, path string, required []string, validate func(T, map[string]jsontext.Value, string) error) ([]T, error) {
	if raw.Kind() != '[' {
		return nil, invalidErr(path)
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, invalidErr(path)
	}
	out := make([]T, len(items))
	for i, itemRaw := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		decoded, err := decodeTypedObject(itemRaw, itemPath, required, validate)
		if err != nil {
			return nil, err
		}
		out[i] = decoded
	}
	return out, nil
}

func decodeSectionSlice[T any](root map[string]jsontext.Value, key string, required []string, validate func(T, map[string]jsontext.Value, string) error) ([]T, error) {
	raw, err := requireField(root, "profile", key)
	if err != nil {
		return nil, err
	}
	return decodeTypedSlice(raw, "profile."+key, required, validate)
}

func checkPairs(path string, pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if err := checkFieldControl(path, pairs[i], pairs[i+1]); err != nil {
			return err
		}
	}
	return nil
}

// ParseProfile decodes, safety-checks, and validates all sections of a /api/profile JSON payload.
func ParseProfile(payload []byte) (*Profile, error) {
	return ParseProfileSections(payload, SectionAll)
}

// ParseProfileSections enforces global JSON safety limits (UTF-8, single object, MaxDepth, finite numbers)
// and validates only the requested profile sections (defaulting to SectionAll when sections == 0).
func ParseProfileSections(payload []byte, sections ProfileSection) (*Profile, error) {
	if err := validateJSON(payload, "profile"); err != nil {
		return nil, err
	}
	root, err := decodeObjectRaw(jsontext.Value(payload), "profile")
	if err != nil {
		return nil, err
	}
	if sections == 0 {
		sections = SectionAll
	}
	profile := &Profile{Raw: root}
	decoders := []struct {
		flag ProfileSection
		fn   func() error
	}{
		{SectionMetadata, func() error {
			raw, err := requireField(root, "profile", "metadata")
			if err != nil {
				return err
			}
			profile.Metadata, err = decodeMetadata(raw, "profile.metadata")
			return err
		}},
		{SectionBiography, func() error {
			raw, err := requireField(root, "profile", "biography")
			if err != nil {
				return err
			}
			profile.Biography, err = decodeStringSlice(raw, "profile.biography")
			return err
		}},
		{SectionExpertise, func() error {
			var err error
			profile.Expertise, err = decodeSectionSlice(root, "expertise", []string{"title", "description"}, validateExpertise)
			return err
		}},
		{SectionExperience, func() error {
			var err error
			profile.Experience, err = decodeSectionSlice(root, "experience", []string{"company", "title", "description", "tags"}, validateExperience)
			return err
		}},
		{SectionLeadership, func() error {
			var err error
			profile.Leadership, err = decodeSectionSlice(root, "leadership", []string{"organization", "role", "description", "url"}, validateLeadership)
			return err
		}},
		{SectionCertifications, func() error {
			var err error
			profile.Certifications, err = decodeSectionSlice(root, "certifications", []string{"title", "issuer", "active", "url"}, validateCertification)
			return err
		}},
		{SectionSpecializations, func() error {
			var err error
			profile.Specializations, err = decodeSectionSlice(root, "specializations", []string{"title", "issuer_details", "url"}, validateSpecialization)
			return err
		}},
		{SectionThesis, func() error {
			raw, err := requireField(root, "profile", "thesis")
			if err != nil {
				return err
			}
			profile.Thesis, err = decodeThesis(raw, "profile.thesis")
			return err
		}},
		{SectionPapers, func() error {
			var err error
			profile.Papers, err = decodeSectionSlice(root, "papers", []string{"title", "venue", "url", "code", "code_label"}, validatePaper)
			return err
		}},
		{SectionOpenSource, func() error {
			var err error
			profile.OpenSource, err = decodeSectionSlice(root, "open_source", []string{"title", "description", "href"}, validateOpenSource)
			return err
		}},
		{SectionYoutubeSeries, func() error {
			var err error
			profile.YoutubeSeries, err = decodeSectionSlice(root, "youtube_series", []string{"title", "description", "url"}, validateYoutubeSeries)
			return err
		}},
		{SectionSitePages, func() error {
			var err error
			profile.SitePages, err = decodeSectionSlice(root, "site_pages", []string{"title", "description", "audience", "url"}, validateSitePage)
			return err
		}},
		{SectionArticles, func() error {
			var err error
			profile.Articles, err = decodeSectionSlice(root, "articles", []string{"title", "description", "slug", "date", "tags", "reading_minutes"}, validateArticle)
			return err
		}},
		{SectionServices, func() error {
			var err error
			profile.Services, err = decodeSectionSlice(root, "services", []string{"title", "description", "badge", "cta_url"}, validateService)
			return err
		}},
		{SectionTags, func() error {
			var err error
			profile.Tags, err = decodeSectionSlice(root, "tags", []string{"name", "description"}, validateTag)
			return err
		}},
	}
	for _, dec := range decoders {
		if sections&dec.flag == 0 {
			continue
		}
		if err := dec.fn(); err != nil {
			return nil, err
		}
	}
	return profile, nil
}

func decodeMetadata(raw jsontext.Value, path string) (Metadata, error) {
	required := []string{
		"name", "alternate_name", "job_title", "headline_primary",
		"headline_secondary", "work_location", "email", "site_url", "socials",
	}
	return decodeTypedObject(raw, path, required, func(m Metadata, obj map[string]jsontext.Value, p string) error {
		if err := checkPairs(p,
			"name", m.Name,
			"alternate_name", m.AlternateName,
			"job_title", m.JobTitle,
			"headline_primary", m.HeadlinePrimary,
			"headline_secondary", m.HeadlineSecondary,
			"work_location", m.WorkLocation,
			"email", m.Email,
			"site_url", m.SiteURL,
		); err != nil {
			return err
		}
		_, err := decodeTypedSlice(obj["socials"], p+".socials", []string{"name", "url"}, func(s Social, _ map[string]jsontext.Value, sp string) error {
			return checkPairs(sp, "name", s.Name, "url", s.URL)
		})
		return err
	})
}

func validateExpertise(e Expertise, _ map[string]jsontext.Value, p string) error {
	return checkPairs(p, "title", e.Title, "description", e.Description)
}

func validateExperience(e Experience, obj map[string]jsontext.Value, p string) error {
	if err := checkPairs(p, "company", e.Company, "title", e.Title, "description", e.Description); err != nil {
		return err
	}
	_, err := decodeStringSlice(obj["tags"], p+".tags")
	return err
}

func validateLeadership(l Leadership, _ map[string]jsontext.Value, p string) error {
	return checkPairs(p, "organization", l.Organization, "role", l.Role, "description", l.Description, "url", l.URL)
}

func validateCertification(c Certification, _ map[string]jsontext.Value, p string) error {
	return checkPairs(p, "title", c.Title, "issuer", c.Issuer, "url", c.URL)
}

func validateSpecialization(s Specialization, _ map[string]jsontext.Value, p string) error {
	return checkPairs(p, "title", s.Title, "issuer_details", s.IssuerDetails, "url", s.URL)
}

func decodeThesis(raw jsontext.Value, path string) (Thesis, error) {
	return decodeTypedObject(raw, path, []string{"title", "institution_details", "description", "url"}, func(t Thesis, obj map[string]jsontext.Value, p string) error {
		if err := checkPairs(p, "title", t.Title, "institution_details", t.InstitutionDetails, "description", t.Description, "url", t.URL); err != nil {
			return err
		}
		if linksRaw, ok := obj["links"]; ok && len(linksRaw) > 0 && linksRaw.Kind() != 'n' {
			if _, err := decodeTypedSlice(linksRaw, p+".links", []string{"label", "url"}, func(l ThesisLink, _ map[string]jsontext.Value, lp string) error {
				return checkPairs(lp, "label", l.Label, "url", l.URL)
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func validatePaper(p Paper, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "title", p.Title, "venue", p.Venue, "url", p.URL, "code", p.Code, "code_label", p.CodeLabel)
}

func validateOpenSource(o OpenSourceProject, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "title", o.Title, "description", o.Description, "href", o.Href, "repo", o.Repo)
}

func validateYoutubeSeries(y YoutubeSeries, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "title", y.Title, "description", y.Description, "url", y.URL)
}

func validateSitePage(s SitePage, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "title", s.Title, "description", s.Description, "audience", s.Audience, "url", s.URL)
}

func validateArticle(a Article, obj map[string]jsontext.Value, path string) error {
	rawMin := string(obj["reading_minutes"])
	if strings.ContainsAny(rawMin, ".eE") {
		return invalidErr(path + ".reading_minutes")
	}
	if err := checkPairs(path, "title", a.Title, "description", a.Description, "slug", a.Slug, "date", a.Date); err != nil {
		return err
	}
	_, err := decodeStringSlice(obj["tags"], path+".tags")
	return err
}

func validateService(s Service, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "title", s.Title, "description", s.Description, "badge", s.Badge, "cta_url", s.CTAURL)
}

func validateTag(t Tag, _ map[string]jsontext.Value, path string) error {
	return checkPairs(path, "name", t.Name, "description", t.Description)
}

// ParseNews decodes, safety-checks, and validates a /api/news JSON payload.
func ParseNews(payload []byte) (*NewsArchive, error) {
	if err := validateJSON(payload, "news"); err != nil {
		return nil, err
	}
	root, err := decodeObjectRaw(jsontext.Value(payload), "news")
	if err != nil {
		return nil, err
	}
	urlRaw, err := requireField(root, "news", "url")
	if err != nil {
		return nil, err
	}
	var archiveURL string
	if err := json.Unmarshal(urlRaw, &archiveURL); err != nil {
		return nil, invalidErr("news.url")
	}
	if err := checkFieldControl("news", "url", archiveURL); err != nil {
		return nil, err
	}
	edsRaw, err := requireField(root, "news", "editions")
	if err != nil {
		return nil, err
	}
	editions, err := decodeTypedSlice(edsRaw, "news.editions", []string{"slug", "date", "title", "url", "items"}, validateNewsEdition)
	if err != nil {
		return nil, err
	}
	return &NewsArchive{URL: archiveURL, Editions: editions}, nil
}

func validateNewsEdition(ed NewsEdition, obj map[string]jsontext.Value, path string) error {
	if err := checkPairs(path,
		"slug", ed.Slug,
		"date", ed.Date,
		"title", ed.Title,
		"topic", ed.Topic,
		"description", ed.Description,
		"url", ed.URL,
		"markdown_url", ed.MarkdownURL,
	); err != nil {
		return err
	}
	_, err := decodeTypedSlice(obj["items"], path+".items", []string{"title", "url", "domain", "description"}, validateNewsItem)
	return err
}

func validateNewsItem(it NewsItem, obj map[string]jsontext.Value, path string) error {
	if err := checkPairs(path,
		"title", it.Title,
		"url", it.URL,
		"domain", it.Domain,
		"description", it.Description,
		"medium", it.Medium,
	); err != nil {
		return err
	}
	if catsRaw, ok := obj["categories"]; ok && len(catsRaw) > 0 && catsRaw.Kind() != 'n' {
		if _, err := decodeStringSlice(catsRaw, path+".categories"); err != nil {
			return err
		}
	}
	return nil
}

// ParseMarkdown validates an article body payload, rejecting HTML error pages and control sequences.
func ParseMarkdown(payload []byte) (string, error) {
	if !utf8.Valid(payload) {
		return "", errs.Runtime("the article was not UTF-8 text")
	}
	text := string(payload)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.HasPrefix(trimmed, "<") {
		return "", errs.Runtime("the article endpoint did not return Markdown")
	}
	if textguard.HasControlChars(text) {
		return "", errs.Runtime("the article contained terminal control characters")
	}
	return text, nil
}

// LoadProfile fetches and validates all sections of the live portfolio document.
func (c *Client) LoadProfile(ctx context.Context) (*Profile, error) {
	return c.LoadProfileSections(ctx, SectionAll)
}

// LoadProfileSections fetches the live portfolio document and validates only the requested sections.
func (c *Client) LoadProfileSections(ctx context.Context, sections ProfileSection) (*Profile, error) {
	data, err := c.Download(ctx, c.profileURL, "application/json")
	if err != nil {
		return nil, err
	}
	return ParseProfileSections(data, sections)
}

// LoadNews fetches and validates the live daily news archive.
func (c *Client) LoadNews(ctx context.Context) (*NewsArchive, error) {
	u, err := OriginURL(c.profileURL, NewsPath)
	if err != nil {
		return nil, err
	}
	data, err := c.Download(ctx, u, "application/json")
	if err != nil {
		return nil, err
	}
	return ParseNews(data)
}

// LoadArticle fetches and validates one published article's Markdown source.
func (c *Client) LoadArticle(ctx context.Context, slug string) (string, error) {
	u, err := ArticleURL(c.profileURL, slug)
	if err != nil {
		return "", err
	}
	data, err := c.Download(ctx, u, "text/markdown")
	if err != nil {
		return "", err
	}
	return ParseMarkdown(data)
}

// LoadNewsMarkdown fetches and validates one news edition's Markdown source from a safe same-origin URL.
func (c *Client) LoadNewsMarkdown(ctx context.Context, edition NewsEdition) (string, error) {
	u, err := NewsMarkdownURL(c.profileURL, edition)
	if err != nil {
		return "", err
	}
	data, err := c.Download(ctx, u, "text/markdown")
	if err != nil {
		return "", err
	}
	return ParseMarkdown(data)
}
