package handlers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"lumintora/pkg/httputil"
	"lumintora/pkg/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/lib/pq"
)

type BlogHandler struct{ db *sql.DB }

func NewBlogHandler(db *sql.DB) *BlogHandler { return &BlogHandler{db: db} }

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonSlug.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 80 {
		s = strings.Trim(s[:80], "-")
	}
	if s == "" {
		s = "post"
	}
	return s
}

func randSuffix() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func excerptOf(content, given string) string {
	if e := strings.TrimSpace(given); e != "" {
		if len(e) > 400 {
			return e[:400]
		}
		return e
	}
	plain := strings.Join(strings.Fields(content), " ")
	if len(plain) > 200 {
		return strings.TrimSpace(plain[:200]) + "…"
	}
	return plain
}

type blogPost struct {
	ID           string     `json:"id"`
	Slug         string     `json:"slug"`
	Title        string     `json:"title"`
	Excerpt      string     `json:"excerpt"`
	Content      string     `json:"content,omitempty"`
	Tags         []string   `json:"tags"`
	CoverURL     string     `json:"cover_url,omitempty"`
	Status       string     `json:"status"`
	Views        int        `json:"views"`
	PublishedAt  *time.Time `json:"published_at"`
	CreatedAt    time.Time  `json:"created_at"`
	AuthorID     string     `json:"author_id"`
	AuthorName   string     `json:"author_name"`
	AuthorUser   string     `json:"author_username"`
	AuthorAvatar string     `json:"author_avatar"`
}

const blogCols = `b.id, b.slug, b.title, COALESCE(b.excerpt,''), b.tags, COALESCE(b.cover_url,''),
	b.status, b.views, b.published_at, b.created_at,
	b.author_id, u.name, COALESCE(u.username,''), COALESCE(u.avatar_url,'')`

func scanBlog(rows interface{ Scan(...interface{}) error }, withContent bool, content *string) (blogPost, error) {
	var p blogPost
	var pub sql.NullTime
	var dest []interface{}
	if withContent {
		dest = []interface{}{&p.ID, &p.Slug, &p.Title, &p.Excerpt, content, pq.Array(&p.Tags), &p.CoverURL,
			&p.Status, &p.Views, &pub, &p.CreatedAt, &p.AuthorID, &p.AuthorName, &p.AuthorUser, &p.AuthorAvatar}
	} else {
		dest = []interface{}{&p.ID, &p.Slug, &p.Title, &p.Excerpt, pq.Array(&p.Tags), &p.CoverURL,
			&p.Status, &p.Views, &pub, &p.CreatedAt, &p.AuthorID, &p.AuthorName, &p.AuthorUser, &p.AuthorAvatar}
	}
	if err := rows.Scan(dest...); err != nil {
		return p, err
	}
	if pub.Valid {
		t := pub.Time
		p.PublishedAt = &t
	}
	if withContent {
		p.Content = *content
	}
	return p, nil
}

// GET /api/v1/blog — list published posts (public).
func (h *BlogHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT b.id, b.slug, b.title, COALESCE(b.excerpt,''), b.tags, COALESCE(b.cover_url,''),
			b.status, b.views, b.published_at, b.created_at,
			b.author_id, u.name, COALESCE(u.username,''), COALESCE(u.avatar_url,'')
		 FROM blog_posts b JOIN users u ON u.id = b.author_id
		 WHERE b.status = 'published'
		 ORDER BY b.published_at DESC NULLS LAST LIMIT 100`)
	if err != nil {
		httputil.Error(w, "could not load posts", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	posts := []blogPost{}
	for rows.Next() {
		p, err := scanBlog(rows, false, nil)
		if err != nil {
			httputil.Error(w, "could not read posts", http.StatusInternalServerError)
			return
		}
		posts = append(posts, p)
	}
	httputil.OK(w, map[string]interface{}{"posts": posts})
}

// GET /api/v1/blog/{slug} — single published post (public). Bumps view count.
func (h *BlogHandler) Get(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	var content string
	row := h.db.QueryRowContext(r.Context(),
		`SELECT b.id, b.slug, b.title, COALESCE(b.excerpt,''), b.content, b.tags, COALESCE(b.cover_url,''),
			b.status, b.views, b.published_at, b.created_at,
			b.author_id, u.name, COALESCE(u.username,''), COALESCE(u.avatar_url,'')
		 FROM blog_posts b JOIN users u ON u.id = b.author_id
		 WHERE b.slug = $1 AND b.status = 'published'`, slug)
	p, err := scanBlog(row, true, &content)
	if err != nil {
		httputil.Error(w, "post not found", http.StatusNotFound)
		return
	}
	_, _ = h.db.ExecContext(r.Context(), `UPDATE blog_posts SET views = views + 1 WHERE slug = $1`, slug)
	p.Views++
	httputil.OK(w, p)
}

// GET /api/v1/me/blog — the signed-in user's posts (any status).
func (h *BlogHandler) Mine(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT b.id, b.slug, b.title, COALESCE(b.excerpt,''), b.tags, COALESCE(b.cover_url,''),
			b.status, b.views, b.published_at, b.created_at,
			b.author_id, u.name, COALESCE(u.username,''), COALESCE(u.avatar_url,'')
		 FROM blog_posts b JOIN users u ON u.id = b.author_id
		 WHERE b.author_id = $1 ORDER BY b.created_at DESC`, uid)
	if err != nil {
		httputil.Error(w, "could not load your posts", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	posts := []blogPost{}
	for rows.Next() {
		p, err := scanBlog(rows, false, nil)
		if err != nil {
			httputil.Error(w, "could not read your posts", http.StatusInternalServerError)
			return
		}
		posts = append(posts, p)
	}
	httputil.OK(w, map[string]interface{}{"posts": posts})
}

// POST /api/v1/blog — create (and optionally publish) a post.
func (h *BlogHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	var req struct {
		Title    string   `json:"title"`
		Content  string   `json:"content"`
		Excerpt  string   `json:"excerpt"`
		Tags     []string `json:"tags"`
		CoverURL string   `json:"cover_url"`
		Status   string   `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Content == "" {
		httputil.Error(w, "title and content are required", http.StatusBadRequest)
		return
	}
	status := "published"
	if req.Status == "draft" {
		status = "draft"
	}
	if req.Tags == nil {
		req.Tags = []string{}
	}
	slug := slugify(req.Title) + "-" + randSuffix()
	var publishedAt interface{}
	if status == "published" {
		publishedAt = time.Now()
	}

	var id string
	err := h.db.QueryRowContext(r.Context(),
		`INSERT INTO blog_posts (author_id, slug, title, excerpt, content, tags, cover_url, status, published_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		uid, slug, req.Title, excerptOf(req.Content, req.Excerpt), req.Content,
		pq.Array(req.Tags), nullStr(req.CoverURL), status, publishedAt,
	).Scan(&id)
	if err != nil {
		httputil.Error(w, "could not save your post", http.StatusInternalServerError)
		return
	}
	httputil.Created(w, map[string]string{"id": id, "slug": slug, "status": status})
}

// PATCH /api/v1/blog/{slug} — update / publish your own post.
func (h *BlogHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	var req struct {
		Title    string   `json:"title"`
		Content  string   `json:"content"`
		Excerpt  string   `json:"excerpt"`
		Tags     []string `json:"tags"`
		CoverURL string   `json:"cover_url"`
		Status   string   `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	if req.Title == "" || req.Content == "" {
		httputil.Error(w, "title and content are required", http.StatusBadRequest)
		return
	}
	status := "published"
	if req.Status == "draft" {
		status = "draft"
	}
	if req.Tags == nil {
		req.Tags = []string{}
	}
	res, err := h.db.ExecContext(r.Context(),
		`UPDATE blog_posts
		 SET title=$1, content=$2, excerpt=$3, tags=$4, cover_url=$5, status=$6,
		     published_at = CASE WHEN $6='published' AND published_at IS NULL THEN NOW() ELSE published_at END,
		     updated_at = NOW()
		 WHERE slug=$7 AND author_id=$8`,
		req.Title, req.Content, excerptOf(req.Content, req.Excerpt),
		pq.Array(req.Tags), nullStr(req.CoverURL), status, slug, uid)
	if err != nil {
		httputil.Error(w, "could not update your post", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httputil.Error(w, "post not found", http.StatusNotFound)
		return
	}
	httputil.OK(w, map[string]string{"slug": slug, "status": status})
}

// DELETE /api/v1/blog/{slug} — delete your own post.
func (h *BlogHandler) Delete(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	res, err := h.db.ExecContext(r.Context(),
		`DELETE FROM blog_posts WHERE slug=$1 AND author_id=$2`, slug, uid)
	if err != nil {
		httputil.Error(w, "could not delete your post", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httputil.Error(w, "post not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func nullStr(s string) interface{} {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return nil
}
