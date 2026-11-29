"""TypedDict response schemas for www.fmind.dev API documents."""

from typing import NotRequired, TypedDict


class Social(TypedDict):
    name: str
    url: str


class Metadata(TypedDict):
    name: str
    alternate_name: str
    job_title: str
    headline_primary: str
    headline_secondary: str
    work_location: str
    email: str
    site_url: str
    socials: list[Social]


class Expertise(TypedDict):
    title: str
    description: str


class Experience(TypedDict):
    company: str
    title: str
    description: str
    tags: list[str]


class Leadership(TypedDict):
    organization: str
    role: str
    description: str
    url: str


class Certification(TypedDict):
    title: str
    issuer: str
    active: bool
    url: str


class Specialization(TypedDict):
    title: str
    issuer_details: str
    url: str


class ThesisLink(TypedDict):
    label: str
    url: str


class Thesis(TypedDict):
    title: str
    institution_details: str
    description: str
    url: str
    links: NotRequired[list[ThesisLink] | None]


class Paper(TypedDict):
    title: str
    venue: str
    url: str
    code: str
    code_label: str


class OpenSourceProject(TypedDict):
    title: str
    description: str
    href: str
    repo: NotRequired[str | None]


class YoutubeSeries(TypedDict):
    title: str
    description: str
    url: str


class SitePage(TypedDict):
    title: str
    description: str
    audience: str
    url: str


class Article(TypedDict):
    title: str
    description: str
    slug: str
    date: str
    tags: list[str]
    reading_minutes: int


class Service(TypedDict):
    title: str
    description: str
    badge: str
    cta_url: str


class Tag(TypedDict):
    name: str
    description: str


class ProjectsPayload(TypedDict):
    open_source: list[OpenSourceProject]
    youtube_series: list[YoutubeSeries]


class Profile(TypedDict):
    metadata: Metadata
    biography: list[str]
    expertise: list[Expertise]
    experience: list[Experience]
    leadership: list[Leadership]
    certifications: list[Certification]
    specializations: list[Specialization]
    thesis: Thesis
    papers: list[Paper]
    open_source: list[OpenSourceProject]
    youtube_series: list[YoutubeSeries]
    site_pages: list[SitePage]
    articles: list[Article]
    services: list[Service]
    tags: list[Tag]


class NewsItem(TypedDict):
    title: str
    url: str
    domain: str
    description: str


class NewsEdition(TypedDict):
    slug: str
    date: str
    title: str
    url: str
    items: list[NewsItem]


class NewsArchive(TypedDict):
    url: str
    editions: list[NewsEdition]
