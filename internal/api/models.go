package api

import "encoding/json/jsontext"

// Social describes a social profile link published in metadata.
type Social struct {
	Name  string                    `json:"name"`
	URL   string                    `json:"url"`
	Extra map[string]jsontext.Value `json:",embed"`
}

// Metadata describes top-level identity fields from /api/profile.
type Metadata struct {
	Name              string                    `json:"name"`
	AlternateName     string                    `json:"alternate_name"`
	JobTitle          string                    `json:"job_title"`
	HeadlinePrimary   string                    `json:"headline_primary"`
	HeadlineSecondary string                    `json:"headline_secondary"`
	WorkLocation      string                    `json:"work_location"`
	Email             string                    `json:"email"`
	SiteURL           string                    `json:"site_url"`
	Socials           []Social                  `json:"socials"`
	Extra             map[string]jsontext.Value `json:",embed"`
}

// Expertise describes a core expertise card.
type Expertise struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// Experience describes a single engagement entry.
type Experience struct {
	Company     string                    `json:"company"`
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Tags        []string                  `json:"tags"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// Leadership describes a community or advisory role.
type Leadership struct {
	Organization string                    `json:"organization"`
	Role         string                    `json:"role"`
	Description  string                    `json:"description"`
	URL          string                    `json:"url"`
	Extra        map[string]jsontext.Value `json:",embed"`
}

// Certification describes a credential badge.
type Certification struct {
	Title  string                    `json:"title"`
	Issuer string                    `json:"issuer"`
	Active bool                      `json:"active"`
	URL    string                    `json:"url"`
	Extra  map[string]jsontext.Value `json:",embed"`
}

// Specialization describes a specialization entry.
type Specialization struct {
	Title         string                    `json:"title"`
	IssuerDetails string                    `json:"issuer_details"`
	URL           string                    `json:"url"`
	Extra         map[string]jsontext.Value `json:",embed"`
}

// ThesisLink describes a supplementary link for the doctorate entry.
type ThesisLink struct {
	Label string                    `json:"label"`
	URL   string                    `json:"url"`
	Extra map[string]jsontext.Value `json:",embed"`
}

// Thesis describes the doctorate entry.
type Thesis struct {
	Title              string                    `json:"title"`
	InstitutionDetails string                    `json:"institution_details"`
	Description        string                    `json:"description"`
	URL                string                    `json:"url"`
	Links              []ThesisLink              `json:"links,omitempty"`
	Extra              map[string]jsontext.Value `json:",embed"`
}

// Paper describes a peer-reviewed publication.
type Paper struct {
	Title     string                    `json:"title"`
	Venue     string                    `json:"venue"`
	URL       string                    `json:"url"`
	Code      string                    `json:"code"`
	CodeLabel string                    `json:"code_label"`
	Extra     map[string]jsontext.Value `json:",embed"`
}

// OpenSourceProject describes an open-source repository entry.
type OpenSourceProject struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Href        string                    `json:"href"`
	Repo        string                    `json:"repo,omitempty"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// YoutubeSeries describes a video series entry.
type YoutubeSeries struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	URL         string                    `json:"url"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// SitePage describes an interactive site entry.
type SitePage struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Audience    string                    `json:"audience"`
	URL         string                    `json:"url"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// Article describes an article index entry.
type Article struct {
	Title          string                    `json:"title"`
	Description    string                    `json:"description"`
	Slug           string                    `json:"slug"`
	Date           string                    `json:"date"`
	Tags           []string                  `json:"tags"`
	ReadingMinutes int                       `json:"reading_minutes"`
	Extra          map[string]jsontext.Value `json:",embed"`
}

// Service describes a bookable service entry.
type Service struct {
	Title       string                    `json:"title"`
	Description string                    `json:"description"`
	Badge       string                    `json:"badge"`
	CTAURL      string                    `json:"cta_url"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// Tag describes an article tag entry.
type Tag struct {
	Name         string                    `json:"name"`
	Description  string                    `json:"description"`
	ArticleCount *int                      `json:"article_count,omitzero"`
	Extra        map[string]jsontext.Value `json:",embed"`
}

// Profile represents the validated /api/profile document. Raw preserves top-level unknown fields for profile --json.
type Profile struct {
	Metadata        Metadata                  `json:"metadata"`
	Biography       []string                  `json:"biography"`
	Expertise       []Expertise               `json:"expertise"`
	Experience      []Experience              `json:"experience"`
	Leadership      []Leadership              `json:"leadership"`
	Certifications  []Certification           `json:"certifications"`
	Specializations []Specialization          `json:"specializations"`
	Thesis          Thesis                    `json:"thesis"`
	Papers          []Paper                   `json:"papers"`
	OpenSource      []OpenSourceProject       `json:"open_source"`
	YoutubeSeries   []YoutubeSeries           `json:"youtube_series"`
	SitePages       []SitePage                `json:"site_pages"`
	Articles        []Article                 `json:"articles"`
	Services        []Service                 `json:"services"`
	Tags            []Tag                     `json:"tags"`
	Raw             map[string]jsontext.Value `json:"-"`
}

// NewsItem describes a curated daily news link.
type NewsItem struct {
	Title       string                    `json:"title"`
	URL         string                    `json:"url"`
	Domain      string                    `json:"domain"`
	Description string                    `json:"description"`
	Medium      string                    `json:"medium,omitempty"`
	Categories  []string                  `json:"categories,omitempty"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// NewsEdition describes a single daily news edition.
type NewsEdition struct {
	Slug        string                    `json:"slug"`
	Date        string                    `json:"date"`
	Title       string                    `json:"title"`
	Topic       string                    `json:"topic,omitempty"`
	Description string                    `json:"description,omitempty"`
	URL         string                    `json:"url"`
	MarkdownURL string                    `json:"markdown_url,omitempty"`
	Items       []NewsItem                `json:"items"`
	Extra       map[string]jsontext.Value `json:",embed"`
}

// NewsArchive represents the validated /api/news document.
type NewsArchive struct {
	URL      string        `json:"url"`
	Total    int           `json:"total,omitempty"`
	Editions []NewsEdition `json:"editions"`
}
