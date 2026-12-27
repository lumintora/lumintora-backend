package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"lumintora/pkg/httputil"
	"lumintora/pkg/middleware"

	"github.com/go-chi/chi/v5"
)

type HackathonHandler struct{ db *sql.DB }

func NewHackathonHandler(db *sql.DB) *HackathonHandler { return &HackathonHandler{db: db} }

type hackathon struct {
	ID            string     `json:"id"`
	Slug          string     `json:"slug"`
	Title         string     `json:"title"`
	Organization  string     `json:"organization"`
	HostType      string     `json:"host_type"`
	Tagline       string     `json:"tagline"`
	Description   string     `json:"description,omitempty"`
	Theme         string     `json:"theme"`
	Mode          string     `json:"mode"`
	Location      string     `json:"location"`
	Prize         string     `json:"prize"`
	Website       string     `json:"website"`
	ApplyURL      string     `json:"apply_url"`
	StartsAt      *time.Time `json:"starts_at"`
	EndsAt        *time.Time `json:"ends_at"`
	RegisterBy    *time.Time `json:"register_by"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	HostID        string     `json:"host_id"`
	HostName      string     `json:"host_name"`
	Registrations int        `json:"registrations"`
}

func parseTime(s string) interface{} {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	return nil
}

func scanHackathon(row interface{ Scan(...interface{}) error }, withDesc bool) (hackathon, error) {
	var hk hackathon
	var starts, ends, regby sql.NullTime
	var desc string
	base := []interface{}{&hk.ID, &hk.Slug, &hk.Title, &hk.Organization, &hk.HostType,
		&hk.Tagline, &hk.Theme, &hk.Mode, &hk.Location, &hk.Prize, &hk.Website, &hk.ApplyURL,
		&starts, &ends, &regby, &hk.Status, &hk.CreatedAt, &hk.HostID, &hk.HostName, &hk.Registrations}
	if withDesc {
		base = append(base, &desc)
	}
	if err := row.Scan(base...); err != nil {
		return hk, err
	}
	if starts.Valid {
		t := starts.Time
		hk.StartsAt = &t
	}
	if ends.Valid {
		t := ends.Time
		hk.EndsAt = &t
	}
	if regby.Valid {
		t := regby.Time
		hk.RegisterBy = &t
	}
	if withDesc {
		hk.Description = desc
	}
	return hk, nil
}

const hkCols = `h.id, h.slug, h.title, h.organization, h.host_type,
	COALESCE(h.tagline,''), COALESCE(h.theme,''), COALESCE(h.mode,''), COALESCE(h.location,''),
	COALESCE(h.prize,''), COALESCE(h.website,''), COALESCE(h.apply_url,''),
	h.starts_at, h.ends_at, h.register_by, h.status, h.created_at,
	h.host_id, u.name,
	(SELECT COUNT(*) FROM hackathon_registrations hr WHERE hr.hackathon_id = h.id)`

// GET /api/v1/hackathons — list published (public).
func (h *HackathonHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT `+hkCols+`
		 FROM hackathons h JOIN users u ON u.id = h.host_id
		 WHERE h.status = 'published'
		 ORDER BY h.starts_at ASC NULLS LAST, h.created_at DESC LIMIT 200`)
	if err != nil {
		httputil.Error(w, "could not load hackathons", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := []hackathon{}
	for rows.Next() {
		hk, err := scanHackathon(rows, false)
		if err != nil {
			httputil.Error(w, "could not read hackathons", http.StatusInternalServerError)
			return
		}
		list = append(list, hk)
	}
	httputil.OK(w, map[string]interface{}{"hackathons": list})
}

// GET /api/v1/hackathons/{slug} (public).
func (h *HackathonHandler) Get(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	row := h.db.QueryRowContext(r.Context(),
		`SELECT `+hkCols+`, h.description
		 FROM hackathons h JOIN users u ON u.id = h.host_id
		 WHERE h.slug = $1 AND h.status = 'published'`, slug)
	hk, err := scanHackathon(row, true)
	if err != nil {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	httputil.OK(w, hk)
}

// GET /api/v1/me/hackathons — hosted by the signed-in user.
func (h *HackathonHandler) Mine(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT `+hkCols+`
		 FROM hackathons h JOIN users u ON u.id = h.host_id
		 WHERE h.host_id = $1 ORDER BY h.created_at DESC`, uid)
	if err != nil {
		httputil.Error(w, "could not load your hackathons", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := []hackathon{}
	for rows.Next() {
		hk, err := scanHackathon(rows, false)
		if err != nil {
			httputil.Error(w, "could not read your hackathons", http.StatusInternalServerError)
			return
		}
		list = append(list, hk)
	}
	httputil.OK(w, map[string]interface{}{"hackathons": list})
}

type hackathonReq struct {
	Title        string `json:"title"`
	Organization string `json:"organization"`
	HostType     string `json:"host_type"`
	Tagline      string `json:"tagline"`
	Description  string `json:"description"`
	Theme        string `json:"theme"`
	Mode         string `json:"mode"`
	Location     string `json:"location"`
	Prize        string `json:"prize"`
	Website      string `json:"website"`
	ApplyURL     string `json:"apply_url"`
	StartsAt     string `json:"starts_at"`
	EndsAt       string `json:"ends_at"`
	RegisterBy   string `json:"register_by"`
	Status       string `json:"status"`
}

func normHackathon(req *hackathonReq) (string, string) {
	req.Title = strings.TrimSpace(req.Title)
	req.Organization = strings.TrimSpace(req.Organization)
	req.Description = strings.TrimSpace(req.Description)
	hostType := "college"
	if req.HostType == "corporate" {
		hostType = "corporate"
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "offline" && mode != "hybrid" {
		mode = "online"
	}
	return hostType, mode
}

// POST /api/v1/hackathons — host a hackathon (free for colleges and corporates).
func (h *HackathonHandler) Create(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	var req hackathonReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	hostType, mode := normHackathon(&req)
	if req.Title == "" || req.Organization == "" || req.Description == "" {
		httputil.Error(w, "title, organization and description are required", http.StatusBadRequest)
		return
	}
	status := "published"
	if req.Status == "draft" {
		status = "draft"
	}
	slug := slugify(req.Title) + "-" + randSuffix()

	var id string
	err := h.db.QueryRowContext(r.Context(),
		`INSERT INTO hackathons
		 (host_id, slug, title, organization, host_type, tagline, description, theme, mode,
		  location, prize, website, apply_url, starts_at, ends_at, register_by, status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`,
		uid, slug, req.Title, req.Organization, hostType, nullStr(req.Tagline), req.Description,
		nullStr(req.Theme), mode, nullStr(req.Location), nullStr(req.Prize), nullStr(req.Website),
		nullStr(req.ApplyURL), parseTime(req.StartsAt), parseTime(req.EndsAt), parseTime(req.RegisterBy), status,
	).Scan(&id)
	if err != nil {
		httputil.Error(w, "could not save your hackathon", http.StatusInternalServerError)
		return
	}
	httputil.Created(w, map[string]string{"id": id, "slug": slug, "status": status})
}

// PATCH /api/v1/hackathons/{slug} — update your own listing.
func (h *HackathonHandler) Update(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	var req hackathonReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	hostType, mode := normHackathon(&req)
	if req.Title == "" || req.Organization == "" || req.Description == "" {
		httputil.Error(w, "title, organization and description are required", http.StatusBadRequest)
		return
	}
	status := "published"
	if req.Status == "draft" {
		status = "draft"
	}
	res, err := h.db.ExecContext(r.Context(),
		`UPDATE hackathons SET title=$1, organization=$2, host_type=$3, tagline=$4, description=$5,
		   theme=$6, mode=$7, location=$8, prize=$9, website=$10, apply_url=$11,
		   starts_at=$12, ends_at=$13, register_by=$14, status=$15, updated_at=NOW()
		 WHERE slug=$16 AND host_id=$17`,
		req.Title, req.Organization, hostType, nullStr(req.Tagline), req.Description,
		nullStr(req.Theme), mode, nullStr(req.Location), nullStr(req.Prize), nullStr(req.Website),
		nullStr(req.ApplyURL), parseTime(req.StartsAt), parseTime(req.EndsAt), parseTime(req.RegisterBy),
		status, slug, uid)
	if err != nil {
		httputil.Error(w, "could not update your hackathon", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	httputil.OK(w, map[string]string{"slug": slug, "status": status})
}

// DELETE /api/v1/hackathons/{slug} — delete your own listing.
func (h *HackathonHandler) Delete(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	res, err := h.db.ExecContext(r.Context(),
		`DELETE FROM hackathons WHERE slug=$1 AND host_id=$2`, slug, uid)
	if err != nil {
		httputil.Error(w, "could not delete your hackathon", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// lookupHackathon resolves a published hackathon's id and host by slug.
func (h *HackathonHandler) lookupHackathon(r *http.Request, slug string) (id, hostID string, err error) {
	err = h.db.QueryRowContext(r.Context(),
		`SELECT id, host_id FROM hackathons WHERE slug = $1 AND status = 'published'`, slug).Scan(&id, &hostID)
	return
}

func (h *HackathonHandler) regCount(r *http.Request, hackathonID string) int {
	var n int
	_ = h.db.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM hackathon_registrations WHERE hackathon_id = $1`, hackathonID).Scan(&n)
	return n
}

// POST /api/v1/hackathons/{slug}/register — the signed-in user registers to take part.
func (h *HackathonHandler) Register(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	var req struct {
		TeamName string `json:"team_name"`
		Note     string `json:"note"`
	}
	// Body is optional — ignore decode errors on an empty body.
	_ = json.NewDecoder(r.Body).Decode(&req)
	if len(req.Note) > 500 {
		req.Note = req.Note[:500]
	}
	if len(req.TeamName) > 160 {
		req.TeamName = req.TeamName[:160]
	}

	hid, _, err := h.lookupHackathon(r, slug)
	if err != nil {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	_, err = h.db.ExecContext(r.Context(),
		`INSERT INTO hackathon_registrations (hackathon_id, user_id, team_name, note)
		 VALUES ($1,$2,$3,$4)
		 ON CONFLICT (hackathon_id, user_id)
		 DO UPDATE SET team_name = EXCLUDED.team_name, note = EXCLUDED.note`,
		hid, uid, nullStr(req.TeamName), nullStr(req.Note))
	if err != nil {
		httputil.Error(w, "could not register you", http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]interface{}{"registered": true, "registrations": h.regCount(r, hid)})
}

// DELETE /api/v1/hackathons/{slug}/register — the signed-in user withdraws.
func (h *HackathonHandler) Unregister(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	hid, _, err := h.lookupHackathon(r, slug)
	if err != nil {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	_, err = h.db.ExecContext(r.Context(),
		`DELETE FROM hackathon_registrations WHERE hackathon_id = $1 AND user_id = $2`, hid, uid)
	if err != nil {
		httputil.Error(w, "could not update your registration", http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]interface{}{"registered": false, "registrations": h.regCount(r, hid)})
}

// GET /api/v1/hackathons/{slug}/registration — is the signed-in user registered?
func (h *HackathonHandler) MyRegistration(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	hid, _, err := h.lookupHackathon(r, slug)
	if err != nil {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	var team, note sql.NullString
	err = h.db.QueryRowContext(r.Context(),
		`SELECT COALESCE(team_name,''), COALESCE(note,'') FROM hackathon_registrations
		 WHERE hackathon_id = $1 AND user_id = $2`, hid, uid).Scan(&team, &note)
	if err == sql.ErrNoRows {
		httputil.OK(w, map[string]interface{}{"registered": false})
		return
	}
	if err != nil {
		httputil.Error(w, "could not read your registration", http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]interface{}{"registered": true, "team_name": team.String, "note": note.String})
}

type registrant struct {
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	TeamName  string    `json:"team_name"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// GET /api/v1/hackathons/{slug}/registrations — the host's list of registrants.
func (h *HackathonHandler) Registrations(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	slug := chi.URLParam(r, "slug")
	hid, hostID, err := h.lookupHackathon(r, slug)
	if err != nil {
		httputil.Error(w, "hackathon not found", http.StatusNotFound)
		return
	}
	if hostID != uid {
		httputil.Error(w, "only the host can view registrations", http.StatusForbidden)
		return
	}
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT u.name, u.email, COALESCE(hr.team_name,''), COALESCE(hr.note,''), hr.created_at
		 FROM hackathon_registrations hr JOIN users u ON u.id = hr.user_id
		 WHERE hr.hackathon_id = $1 ORDER BY hr.created_at DESC`, hid)
	if err != nil {
		httputil.Error(w, "could not load registrations", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := []registrant{}
	for rows.Next() {
		var rg registrant
		if err := rows.Scan(&rg.Name, &rg.Email, &rg.TeamName, &rg.Note, &rg.CreatedAt); err != nil {
			httputil.Error(w, "could not read registrations", http.StatusInternalServerError)
			return
		}
		list = append(list, rg)
	}
	httputil.OK(w, map[string]interface{}{"registrations": list, "count": len(list)})
}

// GET /api/v1/me/registrations — hackathons the signed-in user has registered for.
func (h *HackathonHandler) MyRegistrations(w http.ResponseWriter, r *http.Request) {
	uid := middleware.GetUserID(r)
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT `+hkCols+`
		 FROM hackathon_registrations hr
		 JOIN hackathons h ON h.id = hr.hackathon_id
		 JOIN users u ON u.id = h.host_id
		 WHERE hr.user_id = $1 ORDER BY hr.created_at DESC`, uid)
	if err != nil {
		httputil.Error(w, "could not load your registrations", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	list := []hackathon{}
	for rows.Next() {
		hk, err := scanHackathon(rows, false)
		if err != nil {
			httputil.Error(w, "could not read your registrations", http.StatusInternalServerError)
			return
		}
		list = append(list, hk)
	}
	httputil.OK(w, map[string]interface{}{"hackathons": list})
}
