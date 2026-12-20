package main

import (
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

//go:embed frontend/dist schema.sql
var assets embed.FS

type server struct {
	db        *sql.DB
	key       []byte
	mu        sync.Mutex
	clients   map[chan any]int
	uploads   string
	sendLimit int
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func openDB(path string) *server {
	db, err := sql.Open("pgx", path)
	check(err)
	db.SetMaxOpenConns(12)
	schema, err := assets.ReadFile("schema.sql")
	check(err)
	_, err = db.Exec(string(schema))
	check(err)
	return &server{db: db, uploads: "data/uploads", sendLimit: 10, key: make([]byte, 32), clients: make(map[chan any]int)}
}

func main() {
	check(os.MkdirAll("data", 0700))
	s := openDB(os.Getenv("DATABASE_URL"))
	defer s.db.Close()
	key, err := os.ReadFile("data/key")
	if os.IsNotExist(err) {
		rand.Read(s.key)
		check(os.WriteFile("data/key", s.key, 0600))
	} else {
		check(err)
		if len(key) != 32 {
			log.Fatal("invalid key")
		}
		s.key = key
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Print("http://", addr)
	srv := http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

type failure struct {
	code    int
	message string
}

func require(ok bool, code int, msg string) {
	if !ok {
		panic(failure{code, msg})
	}
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	check(json.NewEncoder(w).Encode(v))
}

func decode(w http.ResponseWriter, r *http.Request, v any) {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	require(d.Decode(v) == nil, 400, "Некорректный запрос")
}

type session struct {
	ID   int
	Name string
	jwt.RegisteredClaims
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	dir, err := fs.Sub(assets, "frontend/dist")
	check(err)
	mux.Handle("GET /", http.FileServer(http.FS(dir)))
	mux.HandleFunc("POST /api/login", s.auth)
	mux.HandleFunc("POST /api/register", s.auth)
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "session", Path: "/", MaxAge: -1})
		send(w, true)
	})
	protect := func(pattern string, h func(http.ResponseWriter, *http.Request, session)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			c, e := r.Cookie("session")
			require(e == nil, 401, "Войдите в аккаунт")
			var u session
			token, e := jwt.ParseWithClaims(c.Value, &u, func(*jwt.Token) (any, error) { return s.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
			require(e == nil && token.Valid, 401, "Сессия истекла")
			var active bool
			check(s.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT FROM users WHERE id=$1 AND name=$2)", u.ID, u.Name).Scan(&active))
			require(active, 401, "Сессия истекла")
			h(w, r, u)
		})
	}
	protect("GET /api/chats", s.list)
	protect("POST /api/chats", s.create)
	protect("GET /api/chats/{id}/members", s.members)
	protect("POST /api/chats/{id}/members", s.change)
	protect("DELETE /api/chats/{id}/members", s.change)
	protect("PUT /api/chats/{id}/owner", s.change)
	protect("DELETE /api/chats/{id}/members/me", s.leave)
	protect("GET /api/chats/{id}/messages", s.history)
	protect("POST /api/chats/{id}/messages", s.post)
	protect("PUT /api/chats/{id}/read", s.read)
	protect("PUT /api/chats/{id}/mute", s.mute)
	protect("PATCH /api/chats/{id}/messages/{mid}", s.modify)
	protect("DELETE /api/chats/{id}/messages/{mid}", s.modify)
	protect("PUT /api/chats/{id}/messages/{mid}/reaction", s.modify)
	protect("GET /api/chats/{id}/messages/{mid}/file", s.file)

	protect("GET /api/live", s.live)
	safe := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				f, ok := e.(failure)
				if !ok {
					log.Print(e)
					f = failure{500, "Ошибка сервера"}
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(f.code)
				send(w, map[string]string{"error": f.message})
			}
		}()
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		safe.ServeHTTP(w, r)
	})
}

var login = regexp.MustCompile("^[a-z0-9_]{3,24}$")

func normalize(name string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
}

func (s *server) auth(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password string }
	decode(w, r, &in)
	name := normalize(in.Name)
	require(login.MatchString(name), 400, "Логин — от 3 до 24 латинских букв, цифр или _")
	require(len([]rune(in.Password)) >= 8 && len(in.Password) <= 72, 400, "Пароль — от 8 символов до 72 байт")
	var id int
	if r.URL.Path == "/api/register" {
		hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		check(e)
		e = s.db.QueryRow("INSERT INTO users(name,hash) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING id", name, hash).Scan(&id)
		require(e != sql.ErrNoRows, 409, "Логин уже занят")
		check(e)
	} else {
		var hash []byte
		e := s.db.QueryRow("SELECT id,hash FROM users WHERE name=$1", name).Scan(&id, &hash)
		require(e != sql.ErrNoRows, 401, "Неверный логин или пароль")
		check(e)
		require(bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) == nil, 401, "Неверный логин или пароль")
	}
	exp := time.Now().Add(24 * time.Hour)
	claims := session{id, name, jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(exp)}}
	value, e := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	check(e)
	http.SetCookie(w, &http.Cookie{Name: "session", Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || os.Getenv("SECURE_COOKIE") == "1", Expires: exp})
	send(w, name)
}

func chatID(r *http.Request) int {
	id, err := strconv.Atoi(r.PathValue("id"))
	require(err == nil && id > 0, 400, "Неверный номер чата")
	return id
}
