// Chirper API on Laravel Go, modeled on Laravel's 2026 framework benchmark.
//
// Laravel Go has no database layer yet, so the handlers use database/sql and
// run the same three queries Laravel for Rust's paginator and eager loader
// run: a count, the page of chirps, and the authors of that page.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/deonthomasgy/laravel-go/framework/foundation"
	"github.com/deonthomasgy/laravel-go/framework/httpx"
	"github.com/deonthomasgy/laravel-go/framework/routing"
	"github.com/go-sql-driver/mysql"
)

const perPage = 50

type Author struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Chirp struct {
	ID        int64     `json:"id"`
	Text      string    `json:"text"`
	AuthorID  int64     `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Author    *Author   `json:"author"`
}

type pageLink struct {
	URL    *string `json:"url"`
	Label  string  `json:"label"`
	Page   *int    `json:"page,omitempty"`
	Active bool    `json:"active"`
}

// paginator mirrors the JSON shape of a Laravel length-aware paginator.
type paginator struct {
	CurrentPage  int        `json:"current_page"`
	Data         []*Chirp   `json:"data"`
	FirstPageURL string     `json:"first_page_url"`
	From         *int       `json:"from"`
	LastPage     int        `json:"last_page"`
	LastPageURL  string     `json:"last_page_url"`
	Links        []pageLink `json:"links"`
	NextPageURL  *string    `json:"next_page_url"`
	Path         string     `json:"path"`
	PerPage      int        `json:"per_page"`
	PrevPageURL  *string    `json:"prev_page_url"`
	To           *int       `json:"to"`
	Total        int        `json:"total"`
}

type store struct {
	db      *sql.DB
	count   *sql.Stmt
	page    *sql.Stmt
	find    *sql.Stmt
	authors sync.Map // number of ids -> *sql.Stmt
}

func openStore() (*store, error) {
	dsn, err := mysqlDSN(os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	connections := 10
	if value, err := strconv.Atoi(os.Getenv("DB_MAX_CONNECTIONS")); err == nil && value > 0 {
		connections = value
	}
	db.SetMaxOpenConns(connections)
	db.SetMaxIdleConns(connections)
	db.SetConnMaxLifetime(30 * time.Minute)

	s := &store{db: db}
	const columns = "id, text, author_id, created_at, updated_at"
	if s.count, err = db.Prepare("SELECT COUNT(*) FROM chirps"); err != nil {
		return nil, err
	}
	if s.page, err = db.Prepare("SELECT " + columns + " FROM chirps ORDER BY id DESC LIMIT ? OFFSET ?"); err != nil {
		return nil, err
	}
	if s.find, err = db.Prepare("SELECT " + columns + " FROM chirps WHERE id = ? LIMIT 1"); err != nil {
		return nil, err
	}
	return s, nil
}

// mysqlDSN converts a mysql://user:pass@host:port/name URL into a driver DSN.
func mysqlDSN(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "mysql" || parsed.Host == "" || strings.Trim(parsed.Path, "/") == "" {
		return "", errors.New("DATABASE_URL must be a mysql:// URL with a database name")
	}
	config := mysql.NewConfig()
	config.Net = "tcp"
	config.Addr = parsed.Host
	if parsed.Port() == "" {
		config.Addr = parsed.Host + ":3306"
	}
	config.User = parsed.User.Username()
	config.Passwd, _ = parsed.User.Password()
	config.DBName = strings.Trim(parsed.Path, "/")
	config.ParseTime = true
	config.Loc = time.UTC
	config.Timeout = 5 * time.Second
	config.ReadTimeout = 5 * time.Second
	config.WriteTimeout = 5 * time.Second
	config.Params = map[string]string{"time_zone": "'+00:00'"}
	return config.FormatDSN(), nil
}

func scanChirp(row interface{ Scan(...any) error }) (*Chirp, error) {
	chirp := &Chirp{}
	err := row.Scan(&chirp.ID, &chirp.Text, &chirp.AuthorID, &chirp.CreatedAt, &chirp.UpdatedAt)
	return chirp, err
}

// loadAuthors attaches each chirp's author with one WHERE id IN (...) query.
func (s *store) loadAuthors(ctx context.Context, chirps []*Chirp) error {
	if len(chirps) == 0 {
		return nil
	}
	seen := make(map[int64]*Author, 10)
	ids := make([]any, 0, 10)
	for _, chirp := range chirps {
		if _, ok := seen[chirp.AuthorID]; !ok {
			seen[chirp.AuthorID] = nil
			ids = append(ids, chirp.AuthorID)
		}
	}
	cached, ok := s.authors.Load(len(ids))
	if !ok {
		query := "SELECT id, username, created_at, updated_at FROM authors WHERE id IN (?" +
			strings.Repeat(", ?", len(ids)-1) + ")"
		statement, err := s.db.Prepare(query)
		if err != nil {
			return err
		}
		cached, _ = s.authors.LoadOrStore(len(ids), statement)
	}
	rows, err := cached.(*sql.Stmt).QueryContext(ctx, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		author := &Author{}
		if err := rows.Scan(&author.ID, &author.Username, &author.CreatedAt, &author.UpdatedAt); err != nil {
			return err
		}
		seen[author.ID] = author
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, chirp := range chirps {
		chirp.Author = seen[chirp.AuthorID]
	}
	return nil
}

func (s *store) list(ctx context.Context, page int) ([]*Chirp, int, error) {
	var total int
	if err := s.count.QueryRowContext(ctx).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.page.QueryContext(ctx, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	chirps := make([]*Chirp, 0, perPage)
	for rows.Next() {
		chirp, err := scanChirp(rows)
		if err != nil {
			return nil, 0, err
		}
		chirps = append(chirps, chirp)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return chirps, total, s.loadAuthors(ctx, chirps)
}

func paginate(base string, chirps []*Chirp, total, page int) paginator {
	path := base + "/api/v1/chirps"
	link := func(n int) string { return path + "?page=" + strconv.Itoa(n) }
	optional := func(ok bool, n int) *string {
		if !ok {
			return nil
		}
		value := link(n)
		return &value
	}
	last := max(1, (total+perPage-1)/perPage)

	result := paginator{
		CurrentPage:  page,
		Data:         chirps,
		FirstPageURL: link(1),
		LastPage:     last,
		LastPageURL:  link(last),
		NextPageURL:  optional(page < last, page+1),
		Path:         path,
		PerPage:      perPage,
		PrevPageURL:  optional(page > 1, page-1),
		Total:        total,
	}
	if len(chirps) > 0 {
		from, to := (page-1)*perPage+1, (page-1)*perPage+len(chirps)
		result.From, result.To = &from, &to
	}
	previous, next := page-1, page+1
	result.Links = append(result.Links, pageLink{URL: result.PrevPageURL, Label: "&laquo; Previous", Page: &previous})
	for n := 1; n <= last; n++ {
		number, target := n, link(n)
		result.Links = append(result.Links, pageLink{URL: &target, Label: strconv.Itoa(n), Page: &number, Active: n == page})
	}
	result.Links = append(result.Links, pageLink{URL: result.NextPageURL, Label: "Next &raquo;", Page: &next})
	if page <= 1 {
		result.Links[0].Page = nil
	}
	if page >= last {
		result.Links[len(result.Links)-1].Page = nil
	}
	return result
}

func main() {
	chirps, err := openStore()
	if err != nil {
		log.Fatal(err)
	}
	base := strings.TrimRight(os.Getenv("APP_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:18000"
	}

	app := foundation.New(func(router *routing.Router) {
		router.Get("/up", func(request *httpx.Request) *httpx.Response {
			return httpx.Text("")
		})

		router.Get("/api/v1/chirps", func(request *httpx.Request) *httpx.Response {
			page := 1
			if raw := request.Query("page"); raw != "" {
				if value, err := strconv.Atoi(raw); err == nil && value > 0 {
					page = value
				}
			}
			rows, total, err := chirps.list(request.Context(), page)
			if err != nil {
				return httpx.JSONError(http.StatusInternalServerError, "Server Error")
			}
			return httpx.JSON(http.StatusOK, paginate(base, rows, total, page))
		})

		router.Get("/api/v1/chirps/{id}", func(request *httpx.Request) *httpx.Response {
			id, err := strconv.ParseInt(request.Param("id"), 10, 64)
			if err != nil || id < 1 {
				return httpx.JSONError(http.StatusNotFound, "Not Found")
			}
			chirp, err := scanChirp(chirps.find.QueryRowContext(request.Context(), id))
			if errors.Is(err, sql.ErrNoRows) {
				return httpx.JSONError(http.StatusNotFound, fmt.Sprintf("No query results for model `Chirp` with the key `%d`.", id))
			}
			if err == nil {
				err = chirps.loadAuthors(request.Context(), []*Chirp{chirp})
			}
			if err != nil {
				return httpx.JSONError(http.StatusInternalServerError, "Server Error")
			}
			return httpx.JSON(http.StatusOK, chirp)
		})
	})
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
