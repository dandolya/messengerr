package main

import (
	"crypto/rand"
	"database/sql"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxFile = 10 << 20

type postInput struct {
	Body            string
	Reply           int
	file            []byte
	filename, media string
}

func parsePost(w http.ResponseWriter, r *http.Request) postInput {
	var in postInput
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxFile+65536)
		require(r.ParseMultipartForm(maxFile+65536) == nil, 413, "Неверный формат или файл больше 10 МБ")
		defer r.MultipartForm.RemoveAll()
		in.Body = r.PostFormValue("body")
		if id := r.PostFormValue("reply"); id != "" {
			v, e := strconv.Atoi(id)
			require(e == nil, 400, "Некорректный ответ")
			in.Reply = v
		}
		f, header, e := r.FormFile("file")
		require(e == nil, 400, "Выберите файл")
		defer f.Close()
		require(header.Size > 0 && header.Size <= maxFile, 413, "Размер файла должен быть от 1 байта до 10 МБ")
		in.filename = filepath.Base(header.Filename)
		require(len(in.filename) <= 255, 400, "Слишком длинное имя файла")
		in.file, e = io.ReadAll(f)
		check(e)
		switch t := http.DetectContentType(in.file); t {
		case "image/png", "image/jpeg", "image/gif", "image/webp":
			in.media = t
		default:
			in.media = "application/octet-stream"
		}
	} else {
		decode(w, r, &in)
	}
	in.Body = strings.TrimSpace(in.Body)
	require((in.Body != "" || in.file != nil) && len([]rune(in.Body)) <= 4000, 400, "Введите текст до 4000 символов или прикрепите файл")
	return in
}

func (s *server) save(data []byte) string {
	check(os.MkdirAll(s.uploads, 0700))
	name := rand.Text()
	path := filepath.Join(s.uploads, name)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(e)
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		os.Remove(path)
		check(e)
		check(closeErr)
	}
	return name
}

func (s *server) file(w http.ResponseWriter, r *http.Request, u session) {
	var name, media, key string
	e := s.db.QueryRow(`SELECT filename,media,storage FROM messages m JOIN members x ON m.chat=x.chat
 WHERE m.chat=$1 AND m.id=$2 AND x.uid=$3 AND NOT deleted AND storage<>''`, chatID(r), messageID(r), u.ID).Scan(&name, &media, &key)
	require(e != sql.ErrNoRows, 404, "Файл недоступен")
	check(e)
	f, e := os.Open(filepath.Join(s.uploads, key))
	require(e == nil, 404, "Файл недоступен")
	defer f.Close()
	stat, e := f.Stat()
	check(e)
	mode := "attachment"
	if strings.HasPrefix(media, "image/") && !r.URL.Query().Has("download") {
		mode = "inline"
	}
	w.Header().Set("Content-Type", media)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(mode, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, stat.ModTime(), f)
}
