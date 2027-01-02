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
	"slices"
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

type decodePathError struct {
	relPath string
}

func (e *decodePathError) Error() string { return e.relPath }

func invalidErr(path string) error {
	name := path
	if i := strings.IndexAny(name, ".["); i >= 0 {
		name = name[:i]
	}
	return errs.Runtime(fmt.Sprintf("the %s endpoint returned an invalid %s at %s", name, documents[name], path))
}

func joinDecodePath(base, pointer string) string {
	var out strings.Builder
	out.WriteString(base)
	for tok := range jsontext.Pointer(pointer).Tokens() {
		if _, err := strconv.Atoi(tok); err == nil {
			out.WriteString("[" + tok + "]")
		} else {
			out.WriteString("." + tok)
		}
	}
	return out.String()
}

func mapDecodeErr(basePath string, err error) error {
	if appErr, ok := errors.AsType[*errs.Error](err); ok {
		return appErr
	}
	if pe, ok := errors.AsType[*decodePathError](err); ok {
		return invalidErr(joinDecodePath(basePath, pe.relPath))
	}
	if semErr, ok := errors.AsType[*json.SemanticError](err); ok && semErr.JSONPointer != "" {
		return invalidErr(joinDecodePath(basePath, string(semErr.JSONPointer)))
	}
	return invalidErr(basePath)
}

func unmarshalStrictString(dec *jsontext.Decoder, dst *string) error {
	switch dec.PeekKind() {
	case 'n':
		_, err := dec.ReadToken()
		*dst = ""
		return err
	case '"':
		tok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		s := tok.String()
		if textguard.HasControlChars(s) {
			return errs.Runtime("the website returned terminal control characters")
		}
		*dst = s
		return nil
	default:
		return &decodePathError{relPath: string(dec.StackPointer())}
	}
}

func unmarshalStrictStringSlice(dec *jsontext.Decoder, dst *[]string) error {
	switch dec.PeekKind() {
	case 'n':
		_, err := dec.ReadToken()
		*dst = nil
		return err
	case '[':
		basePtr := string(dec.StackPointer())
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		out := []string{}
		for dec.PeekKind() != ']' {
			if dec.PeekKind() != '"' {
				return &decodePathError{relPath: basePtr + "/" + strconv.Itoa(len(out))}
			}
			tok, err := dec.ReadToken()
			if err != nil {
				return err
			}
			s := tok.String()
			if textguard.HasControlChars(s) {
				return errs.Runtime("the website returned terminal control characters")
			}
			out = append(out, s)
		}
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*dst = out
		return nil
	default:
		return &decodePathError{relPath: string(dec.StackPointer())}
	}
}

func unmarshalStrictInt(dec *jsontext.Decoder, dst *int) error {
	switch dec.PeekKind() {
	case 'n':
		_, err := dec.ReadToken()
		*dst = 0
		return err
	case '0':
		tok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		raw := tok.String()
		if strings.ContainsAny(raw, ".eE") {
			return &decodePathError{relPath: string(dec.StackPointer())}
		}
		v, err := strconv.Atoi(raw)
		if err != nil {
			return &decodePathError{relPath: string(dec.StackPointer())}
		}
		*dst = v
		return nil
	default:
		return &decodePathError{relPath: string(dec.StackPointer())}
	}
}

var leafUnmarshalers = json.JoinUnmarshalers(
	json.UnmarshalFromFunc(unmarshalStrictString),
	json.UnmarshalFromFunc(unmarshalStrictStringSlice),
	json.UnmarshalFromFunc(unmarshalStrictInt),
)

func checkRequiredKeys(raw jsontext.Value, required []string) (string, error) {
	if raw.Kind() != '{' {
		return "", errors.New("expected JSON object")
	}
	if len(required) == 0 {
		return "", nil
	}
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.ReadToken(); err != nil {
		return "", err
	}
	present := make(map[string]bool, len(required))
	for dec.PeekKind() != '}' {
		keyTok, err := dec.ReadToken()
		if err != nil {
			return "", err
		}
		key := keyTok.String()
		valKind := dec.PeekKind()
		if err := dec.SkipValue(); err != nil {
			return "", err
		}
		if slices.Contains(required, key) {
			present[key] = valKind != 'n'
		}
	}
	for _, key := range required {
		if !present[key] {
			return key, nil
		}
	}
	return "", nil
}

func strictObjectUnmarshaler[T any](required ...string) *json.Unmarshalers {
	return json.UnmarshalFromFunc(func(dec *jsontext.Decoder, dst *T) error {
		raw, err := dec.ReadValue()
		if err != nil {
			return err
		}
		basePtr := string(dec.StackPointer())
		if raw.Kind() != '{' {
			return &decodePathError{relPath: basePtr}
		}
		missing, err := checkRequiredKeys(raw, required)
		if err != nil {
			return &decodePathError{relPath: basePtr}
		}
		if missing != "" {
			return &decodePathError{relPath: basePtr + "/" + missing}
		}
		if err := json.Unmarshal(raw, dst, json.WithUnmarshalers(leafUnmarshalers)); err != nil {
			if appErr, ok := errors.AsType[*errs.Error](err); ok {
				return appErr
			}
			if pe, ok := errors.AsType[*decodePathError](err); ok {
				return &decodePathError{relPath: basePtr + pe.relPath}
			}
			if semErr, ok := errors.AsType[*json.SemanticError](err); ok && semErr.JSONPointer != "" {
				return &decodePathError{relPath: basePtr + string(semErr.JSONPointer)}
			}
			return err
		}
		return nil
	})
}

var strictUnmarshalOpts = json.WithUnmarshalers(json.JoinUnmarshalers(
	leafUnmarshalers,
	strictObjectUnmarshaler[Social]("name", "url"),
	strictObjectUnmarshaler[ThesisLink]("label", "url"),
	strictObjectUnmarshaler[NewsItem]("title", "url", "domain", "description"),
))

// validateJSON streams payload with jsontext.Decoder to enforce valid UTF-8, a single JSON object,
// nesting depth <= MaxDepth, finite JSON numbers, and control-free object keys without allocating a map tree.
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
		case '"':
			if d := dec.StackDepth(); d > 0 {
				if k, n := dec.StackIndex(d); k == '{' && n%2 == 1 {
					if textguard.HasControlChars(tok.String()) {
						return errs.Runtime("the website returned terminal control characters")
					}
				}
			}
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

func decodeTypedObject[T any](raw jsontext.Value, path string, required ...string) (T, error) {
	var zero T
	missing, err := checkRequiredKeys(raw, required)
	if err != nil {
		return zero, invalidErr(path)
	}
	if missing != "" {
		return zero, invalidErr(path + "." + missing)
	}
	var dst T
	if err := json.Unmarshal(raw, &dst, strictUnmarshalOpts); err != nil {
		return zero, mapDecodeErr(path, err)
	}
	return dst, nil
}

func decodeTypedSlice[T any](raw jsontext.Value, path string, required ...string) ([]T, error) {
	if raw.Kind() != '[' {
		return nil, invalidErr(path)
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, invalidErr(path)
	}
	out := make([]T, len(items))
	for i, itemRaw := range items {
		decoded, err := decodeTypedObject[T](itemRaw, fmt.Sprintf("%s[%d]", path, i), required...)
		if err != nil {
			return nil, err
		}
		out[i] = decoded
	}
	return out, nil
}

func decodeSectionSlice[T any](root map[string]jsontext.Value, key string, required ...string) ([]T, error) {
	raw, err := requireField(root, "profile", key)
	if err != nil {
		return nil, err
	}
	return decodeTypedSlice[T](raw, "profile."+key, required...)
}

// ParseProfile decodes, safety-checks, and validates all sections of a /api/profile JSON payload.
func ParseProfile(payload []byte) (*Profile, error) {
	return ParseProfileSections(payload, SectionAll)
}

// ParseProfileSections enforces global JSON safety limits (UTF-8, single object, MaxDepth, finite numbers,
// control-free keys) and validates only the requested profile sections (defaulting to SectionAll when sections == 0).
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
			profile.Metadata, err = decodeTypedObject[Metadata](raw, "profile.metadata",
				"name", "alternate_name", "job_title", "headline_primary",
				"headline_secondary", "work_location", "email", "site_url", "socials",
			)
			return err
		}},
		{SectionBiography, func() error {
			raw, err := requireField(root, "profile", "biography")
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &profile.Biography, strictUnmarshalOpts); err != nil {
				return mapDecodeErr("profile.biography", err)
			}
			return nil
		}},
		{SectionExpertise, func() error {
			var err error
			profile.Expertise, err = decodeSectionSlice[Expertise](root, "expertise", "title", "description")
			return err
		}},
		{SectionExperience, func() error {
			var err error
			profile.Experience, err = decodeSectionSlice[Experience](root, "experience", "company", "title", "description", "tags")
			return err
		}},
		{SectionLeadership, func() error {
			var err error
			profile.Leadership, err = decodeSectionSlice[Leadership](root, "leadership", "organization", "role", "description", "url")
			return err
		}},
		{SectionCertifications, func() error {
			var err error
			profile.Certifications, err = decodeSectionSlice[Certification](root, "certifications", "title", "issuer", "active", "url")
			return err
		}},
		{SectionSpecializations, func() error {
			var err error
			profile.Specializations, err = decodeSectionSlice[Specialization](root, "specializations", "title", "issuer_details", "url")
			return err
		}},
		{SectionThesis, func() error {
			raw, err := requireField(root, "profile", "thesis")
			if err != nil {
				return err
			}
			profile.Thesis, err = decodeTypedObject[Thesis](raw, "profile.thesis", "title", "institution_details", "description", "url")
			return err
		}},
		{SectionPapers, func() error {
			var err error
			profile.Papers, err = decodeSectionSlice[Paper](root, "papers", "title", "venue", "url", "code", "code_label")
			return err
		}},
		{SectionOpenSource, func() error {
			var err error
			profile.OpenSource, err = decodeSectionSlice[OpenSourceProject](root, "open_source", "title", "description", "href")
			return err
		}},
		{SectionYoutubeSeries, func() error {
			var err error
			profile.YoutubeSeries, err = decodeSectionSlice[YoutubeSeries](root, "youtube_series", "title", "description", "url")
			return err
		}},
		{SectionSitePages, func() error {
			var err error
			profile.SitePages, err = decodeSectionSlice[SitePage](root, "site_pages", "title", "description", "audience", "url")
			return err
		}},
		{SectionArticles, func() error {
			var err error
			profile.Articles, err = decodeSectionSlice[Article](root, "articles", "title", "description", "slug", "date", "tags", "reading_minutes")
			return err
		}},
		{SectionServices, func() error {
			var err error
			profile.Services, err = decodeSectionSlice[Service](root, "services", "title", "description", "badge", "cta_url")
			return err
		}},
		{SectionTags, func() error {
			var err error
			profile.Tags, err = decodeSectionSlice[Tag](root, "tags", "name", "description")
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
	if err := json.Unmarshal(urlRaw, &archiveURL, strictUnmarshalOpts); err != nil {
		return nil, mapDecodeErr("news.url", err)
	}
	edsRaw, err := requireField(root, "news", "editions")
	if err != nil {
		return nil, err
	}
	editions, err := decodeTypedSlice[NewsEdition](edsRaw, "news.editions", "slug", "date", "title", "url", "items")
	if err != nil {
		return nil, err
	}
	total := len(editions)
	if totalRaw, ok := root["total"]; ok && !bytes.Equal(bytes.TrimSpace(totalRaw), []byte("null")) {
		var parsedTotal int
		if err := json.Unmarshal(totalRaw, &parsedTotal, strictUnmarshalOpts); err != nil {
			return nil, mapDecodeErr("news.total", err)
		}
		if parsedTotal < len(editions) {
			return nil, errs.Runtime("news.total was smaller than returned editions")
		}
		total = parsedTotal
	}
	return &NewsArchive{URL: archiveURL, Total: total, Editions: editions}, nil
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
	return c.LoadNewsPage(ctx, 0)
}

// LoadNewsPage fetches up to limit latest editions via /api/news?limit=<limit>, or the full archive when limit <= 0.
func (c *Client) LoadNewsPage(ctx context.Context, limit int) (*NewsArchive, error) {
	u, err := OriginURL(c.profileURL, NewsPath)
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		u += "?limit=" + strconv.Itoa(limit)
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
