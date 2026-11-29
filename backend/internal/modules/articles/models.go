package articles

import "time"

type Article struct {
	ID             string        `json:"id"`
	Slug           string        `json:"slug"`
	Title          string        `json:"title"`
	Subtitle       string        `json:"subtitle"`
	Content        string        `json:"content"`
	CoverFileID    *string       `json:"cover_file_id,omitempty"`
	Status         string        `json:"status"`
	AuthorID       string        `json:"author_id"`
	CreatedAt      time.Time     `json:"created_at"`
	PublishedAt    *time.Time    `json:"published_at,omitempty"`
	UpdatedAt      time.Time     `json:"updated_at"`
	Attachments    []ArticleFile `json:"attachments"`
	CoverURL       string        `json:"cover_url,omitempty"`
	PublishedFiles []ArticleFile `json:"-"`
}

type ArticleFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	MIMEType string `json:"mime_type,omitempty"`
	Size     *int64 `json:"tamano_bytes,omitempty"`
	URL      string `json:"url,omitempty"`
}
