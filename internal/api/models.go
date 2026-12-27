package api

// Social describes a social profile link published in metadata.
type Social struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Metadata describes top-level identity fields from /api/profile.
type Metadata struct {
	Name              string   `json:"name"`
	AlternateName     string   `json:"alternate_name"`
	JobTitle          string   `json:"job_title"`
	HeadlinePrimary   string   `json:"headline_primary"`
	HeadlineSecondary string   `json:"headline_secondary"`
	WorkLocation      string   `json:"work_location"`
	Email             string   `json:"email"`
	SiteURL           string   `json:"site_url"`
	Socials           []Social `json:"socials"`
}

// Expertise describes a core expertise card.
type Expertise struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Experience describes a single engagement entry.
type Experience struct {
	Company     string   `json:"company"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// Leadership describes a community or advisory role.
type Leadership struct {
	Organization string `json:"organization"`
	Role         string `json:"role"`
	Description  string `json:"description"`
	URL          string `json:"url"`
}

// Certification describes a credential badge.
type Certification struct {
	Title  string `json:"title"`
	Issuer string `json:"issuer"`
	Active bool   `json:"active"`
	URL    string `json:"url"`
}

// Specialization describes a specialization entry.
type Specialization struct {
	Title         string `json:"title"`
	IssuerDetails string `json:"issuer_details"`
	URL           string `json:"url"`
}

// ThesisLink describes a supplementary link for the doctorate entry.
type ThesisLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Thesis describes the doctorate entry.
type Thesis struct {
	Title              string       `json:"title"`
	InstitutionDetails string       `json:"institution_details"`
	Description        string       `json:"description"`
	URL                string       `json:"url"`
	Links              []ThesisLink `json:"links,omitempty"`
}

// Paper describes a peer-reviewed publication.
type Paper struct {
	Title     string `json:"title"`
	Venue     string `json:"venue"`
	URL       string `json:"url"`
	Code      string `json:"code"`
	CodeLabel string `json:"code_label"`
}

// OpenSourceProject describes an open-source repository entry.
type OpenSourceProject struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Href        string `json:"href"`
	Repo        string `json:"repo,omitempty"`
}

// YoutubeSeries describes a video series entry.
type YoutubeSeries struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

// SitePage describes an interactive site entry.
type SitePage struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Audience    string `json:"audience"`
	URL         string `json:"url"`
}

// Article describes an article index entry. Raw retains unknown upstream fields for --json.
type Article struct {
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Slug           string         `json:"slug"`
	Date           string         `json:"date"`
	Tags           []string       `json:"tags"`
	ReadingMinutes int            `json:"reading_minutes"`
	Raw            map[string]any `json:"-"` //allow:dynamic-map forward-compatible /api/profile JSON passthrough
}

// Service describes a bookable service entry.
type Service struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Badge       string `json:"badge"`
	CTAURL      string `json:"cta_url"`
}

// Tag describes an article tag entry.
type Tag struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Profile represents the validated /api/profile document. Raw retains unknown upstream fields for --json.
type Profile struct {
	Metadata        Metadata            `json:"metadata"`
	Biography       []string            `json:"biography"`
	Expertise       []Expertise         `json:"expertise"`
	Experience      []Experience        `json:"experience"`
	Leadership      []Leadership        `json:"leadership"`
	Certifications  []Certification     `json:"certifications"`
	Specializations []Specialization    `json:"specializations"`
	Thesis          Thesis              `json:"thesis"`
	Papers          []Paper             `json:"papers"`
	OpenSource      []OpenSourceProject `json:"open_source"`
	YoutubeSeries   []YoutubeSeries     `json:"youtube_series"`
	SitePages       []SitePage          `json:"site_pages"`
	Articles        []Article           `json:"articles"`
	Services        []Service           `json:"services"`
	Tags            []Tag               `json:"tags"`
	Raw             map[string]any      `json:"-"` //allow:dynamic-map forward-compatible /api/profile JSON passthrough
}

// RawSlice extracts a raw section slice from Profile.Raw, capped to limit when limit >= 0.
func (p *Profile) RawSlice(key string, limit int) []any {
	items, ok := p.Raw[key].([]any)
	if !ok {
		return []any{}
	}
	if limit >= 0 && limit < len(items) {
		return items[:limit]
	}
	return items
}

// NewsItem describes a curated daily news link. Raw retains unknown upstream fields for --json.
type NewsItem struct {
	Title       string         `json:"title"`
	URL         string         `json:"url"`
	Domain      string         `json:"domain"`
	Description string         `json:"description"`
	Medium      string         `json:"medium,omitempty"`
	Categories  []string       `json:"categories,omitempty"`
	Raw         map[string]any `json:"-"` //allow:dynamic-map forward-compatible /api/profile JSON passthrough
}

// NewsEdition describes a single daily news edition. Raw retains unknown upstream fields for --json.
type NewsEdition struct {
	Slug        string         `json:"slug"`
	Date        string         `json:"date"`
	Title       string         `json:"title"`
	Topic       string         `json:"topic,omitempty"`
	Description string         `json:"description,omitempty"`
	URL         string         `json:"url"`
	MarkdownURL string         `json:"markdown_url,omitempty"`
	Items       []NewsItem     `json:"items"`
	Raw         map[string]any `json:"-"` //allow:dynamic-map forward-compatible /api/profile JSON passthrough
}

// NewsArchive represents the validated /api/news document. Raw retains unknown upstream fields for --json.
type NewsArchive struct {
	URL      string         `json:"url"`
	Editions []NewsEdition  `json:"editions"`
	Raw      map[string]any `json:"-"` //allow:dynamic-map forward-compatible /api/profile JSON passthrough
}
