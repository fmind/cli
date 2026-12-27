package api

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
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
	return &Error{Msg: fmt.Sprintf("the %s endpoint returned an invalid %s at %s", name, documents[name], path)}
}

func parseJSONDoc(payload []byte, name string) (map[string]any, error) { //allow:dynamic-map forward-compatible /api/profile JSON parser
	if !utf8.Valid(payload) {
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
	dec := jsontext.NewDecoder(bytes.NewReader(payload))
	val, err := decodeJSONValue(dec, 0, name)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
	obj, ok := val.(map[string]any) //allow:dynamic-map forward-compatible /api/profile JSON parser
	if !ok {
		return nil, invalidErr(name)
	}
	return obj, nil
}

func decodeJSONValue(dec *jsontext.Decoder, depth int, name string) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
	switch tok.Kind() {
	case '{':
		if depth+1 > MaxDepth {
			return nil, &Error{Msg: fmt.Sprintf("the %s endpoint returned a %s nested over %d levels", name, documents[name], MaxDepth)}
		}
		return decodeJSONObject(dec, depth+1, name)
	case '[':
		if depth+1 > MaxDepth {
			return nil, &Error{Msg: fmt.Sprintf("the %s endpoint returned a %s nested over %d levels", name, documents[name], MaxDepth)}
		}
		return decodeJSONArray(dec, depth+1, name)
	case '"':
		return tok.String(), nil
	case 't':
		return true, nil
	case 'f':
		return false, nil
	case 'n':
		return nil, nil //nolint:nilnil // JSON null decodes to a nil value without error
	case '0':
		raw := tok.String()
		f, parseErr := strconv.ParseFloat(raw, 64)
		if math.IsNaN(f) || math.IsInf(f, 0) || (parseErr != nil && !errors.Is(parseErr, strconv.ErrRange)) {
			return nil, &Error{Msg: fmt.Sprintf("the %s endpoint returned a non-finite number", name)}
		}
		return jsontext.Value(append([]byte(nil), raw...)), nil
	default:
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
}

func decodeJSONObject(dec *jsontext.Decoder, depth int, name string) (map[string]any, error) { //allow:dynamic-map forward-compatible /api/profile JSON parser
	obj := make(map[string]any) //allow:dynamic-map forward-compatible /api/profile JSON parser
	for dec.PeekKind() != '}' {
		keyTok, err := dec.ReadToken()
		if err != nil || keyTok.Kind() != '"' {
			return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
		}
		key := keyTok.String()
		val, err := decodeJSONValue(dec, depth, name)
		if err != nil {
			return nil, err
		}
		obj[key] = val
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
	return obj, nil
}

func decodeJSONArray(dec *jsontext.Decoder, depth int, name string) ([]any, error) {
	arr := make([]any, 0)
	for dec.PeekKind() != ']' {
		val, err := decodeJSONValue(dec, depth, name)
		if err != nil {
			return nil, err
		}
		arr = append(arr, val)
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, &Error{Msg: fmt.Sprintf("the %s endpoint did not return JSON", name)}
	}
	return arr, nil
}

func checkString(v any, path string) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", invalidErr(path)
	}
	if HasControlChars(s) {
		return "", &Error{Msg: "the website returned terminal control characters at " + path}
	}
	return s, nil
}

// objReader walks a JSON object recording the first validation error so callers stay linear.
type objReader struct {
	m    map[string]any //allow:dynamic-map forward-compatible /api/profile JSON reader
	path string
	err  error
}

func (r *objReader) field(key string) string {
	return r.path + "." + key
}

func (r *objReader) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

func (r *objReader) str(key string) string {
	if r.err != nil {
		return ""
	}
	p := r.field(key)
	v, ok := r.m[key]
	if !ok {
		r.fail(invalidErr(p))
		return ""
	}
	s, err := checkString(v, p)
	r.fail(err)
	return s
}

func (r *objReader) optStr(key string) string {
	if r.err != nil {
		return ""
	}
	v, ok := r.m[key]
	if !ok || v == nil {
		return ""
	}
	s, err := checkString(v, r.field(key))
	r.fail(err)
	return s
}

func (r *objReader) boolVal(key string) bool {
	if r.err != nil {
		return false
	}
	b, ok := r.m[key].(bool)
	if !ok {
		r.fail(invalidErr(r.field(key)))
		return false
	}
	return b
}

func (r *objReader) intVal(key string) int {
	if r.err != nil {
		return 0
	}
	p := r.field(key)
	raw, ok := r.m[key].(jsontext.Value)
	if !ok {
		r.fail(invalidErr(p))
		return 0
	}
	s := string(raw)
	if strings.ContainsAny(s, ".eE") {
		r.fail(invalidErr(p))
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		r.fail(invalidErr(p))
		return 0
	}
	return n
}

func (r *objReader) strings(key string) []string {
	if r.err != nil {
		return nil
	}
	p := r.field(key)
	arr, ok := r.m[key].([]any)
	if !ok {
		r.fail(invalidErr(p))
		return nil
	}
	out := make([]string, len(arr))
	for i, item := range arr {
		s, err := checkString(item, fmt.Sprintf("%s[%d]", p, i))
		if err != nil {
			r.fail(err)
			return nil
		}
		out[i] = s
	}
	return out
}

func (r *objReader) optStrings(key string) []string {
	if r.err != nil {
		return nil
	}
	v, ok := r.m[key]
	if !ok || v == nil {
		return nil
	}
	return r.strings(key)
}

func (r *objReader) obj(key string) objReader {
	if r.err != nil {
		return objReader{err: r.err}
	}
	p := r.field(key)
	sub, ok := r.m[key].(map[string]any) //allow:dynamic-map forward-compatible /api/profile JSON reader
	if !ok {
		err := invalidErr(p)
		r.fail(err)
		return objReader{err: err}
	}
	return objReader{m: sub, path: p}
}

func decodeSliceObjects[T any](r *objReader, path string, raw any, fn func(*objReader) (T, error)) []T {
	arr, ok := raw.([]any)
	if !ok {
		r.fail(invalidErr(path))
		return nil
	}
	out := make([]T, len(arr))
	for i, item := range arr {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		sub, ok := item.(map[string]any) //allow:dynamic-map forward-compatible /api/profile JSON reader
		if !ok {
			r.fail(invalidErr(itemPath))
			return nil
		}
		sr := objReader{m: sub, path: itemPath}
		parsed, err := fn(&sr)
		if err != nil {
			r.fail(err)
			return nil
		}
		out[i] = parsed
	}
	return out
}

func readSlice[T any](r *objReader, key string, fn func(*objReader) (T, error)) []T {
	if r.err != nil {
		return nil
	}
	p := r.field(key)
	v, ok := r.m[key]
	if !ok {
		r.fail(invalidErr(p))
		return nil
	}
	return decodeSliceObjects(r, p, v, fn)
}

func readOptionalSlice[T any](r *objReader, key string, fn func(*objReader) (T, error)) []T {
	if r.err != nil {
		return nil
	}
	v, ok := r.m[key]
	if !ok || v == nil {
		return nil
	}
	return decodeSliceObjects(r, r.field(key), v, fn)
}

// ParseProfile decodes, safety-checks, and validates all sections of a /api/profile JSON payload.
func ParseProfile(payload []byte) (*Profile, error) {
	return ParseProfileSections(payload, SectionAll)
}

// ParseProfileSections enforces global JSON safety limits (UTF-8, single object, MaxDepth, finite numbers)
// and validates only the requested profile sections (defaulting to SectionAll when sections == 0).
func ParseProfileSections(payload []byte, sections ProfileSection) (*Profile, error) {
	root, err := parseJSONDoc(payload, "profile")
	if err != nil {
		return nil, err
	}
	if sections == 0 {
		sections = SectionAll
	}
	r := objReader{m: root, path: "profile"}
	profile := &Profile{Raw: root}
	if sections&SectionMetadata != 0 {
		meta, metaErr := parseMetadata(r.obj("metadata"))
		r.fail(metaErr)
		profile.Metadata = meta
	}
	if sections&SectionBiography != 0 {
		profile.Biography = r.strings("biography")
	}
	if sections&SectionExpertise != 0 {
		profile.Expertise = readSlice(&r, "expertise", parseExpertise)
	}
	if sections&SectionExperience != 0 {
		profile.Experience = readSlice(&r, "experience", parseExperience)
	}
	if sections&SectionLeadership != 0 {
		profile.Leadership = readSlice(&r, "leadership", parseLeadership)
	}
	if sections&SectionCertifications != 0 {
		profile.Certifications = readSlice(&r, "certifications", parseCertification)
	}
	if sections&SectionSpecializations != 0 {
		profile.Specializations = readSlice(&r, "specializations", parseSpecialization)
	}
	if sections&SectionThesis != 0 {
		profile.Thesis = parseThesis(r.obj("thesis"), &r)
	}
	if sections&SectionPapers != 0 {
		profile.Papers = readSlice(&r, "papers", parsePaper)
	}
	if sections&SectionOpenSource != 0 {
		profile.OpenSource = readSlice(&r, "open_source", parseOpenSource)
	}
	if sections&SectionYoutubeSeries != 0 {
		profile.YoutubeSeries = readSlice(&r, "youtube_series", parseYoutubeSeries)
	}
	if sections&SectionSitePages != 0 {
		profile.SitePages = readSlice(&r, "site_pages", parseSitePage)
	}
	if sections&SectionArticles != 0 {
		profile.Articles = readSlice(&r, "articles", parseArticle)
	}
	if sections&SectionServices != 0 {
		profile.Services = readSlice(&r, "services", parseService)
	}
	if sections&SectionTags != 0 {
		profile.Tags = readSlice(&r, "tags", parseTag)
	}
	if r.err != nil {
		return nil, r.err
	}
	return profile, nil
}

func parseMetadata(r objReader) (Metadata, error) {
	m := Metadata{
		Name:              r.str("name"),
		AlternateName:     r.str("alternate_name"),
		JobTitle:          r.str("job_title"),
		HeadlinePrimary:   r.str("headline_primary"),
		HeadlineSecondary: r.str("headline_secondary"),
		WorkLocation:      r.str("work_location"),
		Email:             r.str("email"),
		SiteURL:           r.str("site_url"),
		Socials: readSlice(&r, "socials", func(sr *objReader) (Social, error) {
			return Social{Name: sr.str("name"), URL: sr.str("url")}, sr.err
		}),
	}
	return m, r.err
}

func parseExpertise(r *objReader) (Expertise, error) {
	return Expertise{Title: r.str("title"), Description: r.str("description")}, r.err
}

func parseExperience(r *objReader) (Experience, error) {
	return Experience{
		Company:     r.str("company"),
		Title:       r.str("title"),
		Description: r.str("description"),
		Tags:        r.strings("tags"),
	}, r.err
}

func parseLeadership(r *objReader) (Leadership, error) {
	return Leadership{
		Organization: r.str("organization"),
		Role:         r.str("role"),
		Description:  r.str("description"),
		URL:          r.str("url"),
	}, r.err
}

func parseCertification(r *objReader) (Certification, error) {
	return Certification{
		Title:  r.str("title"),
		Issuer: r.str("issuer"),
		Active: r.boolVal("active"),
		URL:    r.str("url"),
	}, r.err
}

func parseSpecialization(r *objReader) (Specialization, error) {
	return Specialization{
		Title:         r.str("title"),
		IssuerDetails: r.str("issuer_details"),
		URL:           r.str("url"),
	}, r.err
}

func parseThesis(r objReader, parent *objReader) Thesis {
	t := Thesis{
		Title:              r.str("title"),
		InstitutionDetails: r.str("institution_details"),
		Description:        r.str("description"),
		URL:                r.str("url"),
		Links: readOptionalSlice(&r, "links", func(sr *objReader) (ThesisLink, error) {
			return ThesisLink{Label: sr.str("label"), URL: sr.str("url")}, sr.err
		}),
	}
	parent.fail(r.err)
	return t
}

func parsePaper(r *objReader) (Paper, error) {
	return Paper{
		Title:     r.str("title"),
		Venue:     r.str("venue"),
		URL:       r.str("url"),
		Code:      r.str("code"),
		CodeLabel: r.str("code_label"),
	}, r.err
}

func parseOpenSource(r *objReader) (OpenSourceProject, error) {
	return OpenSourceProject{
		Title:       r.str("title"),
		Description: r.str("description"),
		Href:        r.str("href"),
		Repo:        r.optStr("repo"),
	}, r.err
}

func parseYoutubeSeries(r *objReader) (YoutubeSeries, error) {
	return YoutubeSeries{
		Title:       r.str("title"),
		Description: r.str("description"),
		URL:         r.str("url"),
	}, r.err
}

func parseSitePage(r *objReader) (SitePage, error) {
	return SitePage{
		Title:       r.str("title"),
		Description: r.str("description"),
		Audience:    r.str("audience"),
		URL:         r.str("url"),
	}, r.err
}

func parseArticle(r *objReader) (Article, error) {
	return Article{
		Title:          r.str("title"),
		Description:    r.str("description"),
		Slug:           r.str("slug"),
		Date:           r.str("date"),
		Tags:           r.strings("tags"),
		ReadingMinutes: r.intVal("reading_minutes"),
		Raw:            r.m,
	}, r.err
}

func parseService(r *objReader) (Service, error) {
	return Service{
		Title:       r.str("title"),
		Description: r.str("description"),
		Badge:       r.str("badge"),
		CTAURL:      r.str("cta_url"),
	}, r.err
}

func parseTag(r *objReader) (Tag, error) {
	return Tag{Name: r.str("name"), Description: r.str("description")}, r.err
}

// ParseNews decodes, safety-checks, and validates a /api/news JSON payload.
func ParseNews(payload []byte) (*NewsArchive, error) {
	root, err := parseJSONDoc(payload, "news")
	if err != nil {
		return nil, err
	}
	r := objReader{m: root, path: "news"}
	archive := &NewsArchive{
		URL:      r.str("url"),
		Editions: readSlice(&r, "editions", parseNewsEdition),
		Raw:      root,
	}
	if r.err != nil {
		return nil, r.err
	}
	return archive, nil
}

func parseNewsEdition(r *objReader) (NewsEdition, error) {
	return NewsEdition{
		Slug:        r.str("slug"),
		Date:        r.str("date"),
		Title:       r.str("title"),
		Topic:       r.optStr("topic"),
		Description: r.optStr("description"),
		URL:         r.str("url"),
		MarkdownURL: r.optStr("markdown_url"),
		Items:       readSlice(r, "items", parseNewsItem),
		Raw:         r.m,
	}, r.err
}

func parseNewsItem(r *objReader) (NewsItem, error) {
	return NewsItem{
		Title:       r.str("title"),
		URL:         r.str("url"),
		Domain:      r.str("domain"),
		Description: r.str("description"),
		Medium:      r.optStr("medium"),
		Categories:  r.optStrings("categories"),
		Raw:         r.m,
	}, r.err
}

// ParseMarkdown validates an article body payload, rejecting HTML error pages and control sequences.
func ParseMarkdown(payload []byte) (string, error) {
	if !utf8.Valid(payload) {
		return "", &Error{Msg: "the article was not UTF-8 text"}
	}
	text := string(payload)
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.HasPrefix(trimmed, "<") {
		return "", &Error{Msg: "the article endpoint did not return Markdown"}
	}
	if HasControlChars(text) {
		return "", &Error{Msg: "the article contained terminal control characters"}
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
