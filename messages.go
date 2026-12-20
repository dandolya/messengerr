package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type message struct {
	ID, Chat        int
	Author, Body    string
	Sent            int64
	Edited, Deleted bool
	Filename, Media string
	Quote, Votes    json.RawMessage
	System          bool
}

const messageQuery = `SELECT id, chat, name, body, sent, edited, deleted, filename, media, quote, votes, system_event FROM timeline`

func scanMessage(row interface{ Scan(...any) error }) message {
	var m message
	var quote, votes []byte
	check(row.Scan(&m.ID, &m.Chat, &m.Author, &m.Body, &m.Sent, &m.Edited, &m.Deleted, &m.Filename, &m.Media, &quote, &votes, &m.System))
	m.Quote = quote
	m.Votes = votes
	return m
}

func messageID(r *http.Request) int {
	id, e := strconv.Atoi(r.PathValue("mid"))
	require(e == nil && id > 0, 400, "Некорректный номер сообщения")
	return id
}

func (s *server) post(w http.ResponseWriter, r *http.Request, u session) {
	chat := chatID(r)
	in := parsePost(w, r)
	tx, e := s.db.Begin()
	check(e)
	defer tx.Rollback()
	ids := lockChat(tx, chat, u.ID, false)
	// Serialize the sliding window across all chats of this sender.
	_, e = tx.Exec("SELECT pg_advisory_xact_lock($1)", u.ID)
	check(e)
	now := time.Now().UnixMilli()
	var count int
	check(tx.QueryRow("SELECT count(*) FROM messages WHERE sender=$1 AND sent>$2 AND NOT system_event", u.ID, now-5000).Scan(&count))
	if count >= s.sendLimit {
		w.Header().Set("Retry-After", "5")
		panic(failure{429, "Слишком много сообщений. Подождите 5 секунд"})
	}
	if in.Reply != 0 {
		var ok bool
		check(tx.QueryRow("SELECT EXISTS(SELECT FROM messages WHERE chat=$1 AND id=$2 AND NOT deleted AND NOT system_event)", chat, in.Reply).Scan(&ok))
		require(ok, 400, "Исходное сообщение недоступно")
	}
	var storage string
	committed := false
	if in.file != nil {
		storage = s.save(in.file)
		defer func() {
			if !committed {
				os.Remove(filepath.Join(s.uploads, storage))
			}
		}()
	}
	var id int
	check(tx.QueryRow(`INSERT INTO messages(chat,sender,body,sent,reply,filename,storage,media)
 VALUES($1,$2,$3,$4,nullif($5::int,0),$6,$7,$8) RETURNING id`, chat, u.ID, in.Body, now, in.Reply, in.filename, storage, in.media).Scan(&id))
	m := scanMessage(tx.QueryRow(messageQuery+" WHERE id=$1", id))
	s.commit(tx, ids, m)
	committed = true
	send(w, m)
}

var emoji = map[string]bool{"👍": true, "❤️": true, "😂": true, "🔥": true, "😮": true, "😢": true}

func (s *server) modify(w http.ResponseWriter, r *http.Request, u session) {
	chat, id := chatID(r), messageID(r)
	var in struct{ Body, Emoji string }
	if r.Method != "DELETE" {
		decode(w, r, &in)
	}
	tx, e := s.db.Begin()
	check(e)
	defer tx.Rollback()
	ids := lockChat(tx, chat, u.ID, false)
	var sender int
	var storage string
	e = tx.QueryRow("SELECT sender,storage FROM messages WHERE id=$1 AND chat=$2 AND NOT deleted AND NOT system_event", id, chat).Scan(&sender, &storage)
	require(e != sql.ErrNoRows, 404, "Сообщение недоступно")
	check(e)
	require(sender == u.ID || r.Method == "PUT", 403, "Изменять можно только свои сообщения")
	switch r.Method {
	case "PATCH":
		body := strings.TrimSpace(in.Body)
		require((body != "" || storage != "") && len([]rune(body)) <= 4000, 400, "Некорректный текст")
		_, e = tx.Exec("UPDATE messages SET body=$1,edited=true WHERE id=$2", body, id)
	case "DELETE":
		_, e = tx.Exec("DELETE FROM reactions WHERE message=$1", id)
		check(e)
		_, e = tx.Exec("UPDATE messages SET deleted=true,body='',filename='',storage='',media='',reply=NULL WHERE id=$1", id)
	case "PUT":
		if in.Emoji == "" {
			_, e = tx.Exec("DELETE FROM reactions WHERE message=$1 AND uid=$2", id, u.ID)
		} else {
			require(emoji[in.Emoji], 400, "Неизвестная реакция")
			_, e = tx.Exec(`INSERT INTO reactions(message,uid,emoji) VALUES($1,$2,$3)
 ON CONFLICT(message,uid) DO UPDATE SET emoji=excluded.emoji`, id, u.ID, in.Emoji)
		}
	}
	check(e)
	m := scanMessage(tx.QueryRow(messageQuery+" WHERE id=$1", id))
	s.commit(tx, ids, map[string]message{"update": m})
	if r.Method == "DELETE" && storage != "" {
		os.Remove(filepath.Join(s.uploads, storage))
	}
	send(w, m)
}

func (s *server) read(w http.ResponseWriter, r *http.Request, u session) {
	chat := chatID(r)
	var in struct{ ID int }
	decode(w, r, &in)
	tx, e := s.db.Begin()
	check(e)
	defer tx.Rollback()
	ids := lockChat(tx, chat, u.ID, false)
	result, e := tx.Exec(`UPDATE members SET last_read=$3 WHERE chat=$1 AND uid=$2 AND last_read<$3
 AND EXISTS(SELECT FROM messages WHERE chat=$1 AND id=$3)`, chat, u.ID, in.ID)
	check(e)
	n, e := result.RowsAffected()
	check(e)
	if n > 0 {
		s.commit(tx, ids, map[string]int{"read": chat})
	}
	send(w, true)
}

func (s *server) mute(w http.ResponseWriter, r *http.Request, u session) {
	chat := chatID(r)
	var in struct{ Muted bool }
	decode(w, r, &in)
	tx, e := s.db.Begin()
	check(e)
	defer tx.Rollback()
	res, e := tx.Exec("UPDATE members SET muted=$1 WHERE chat=$2 AND uid=$3", in.Muted, chat, u.ID)
	check(e)
	n, e := res.RowsAffected()
	check(e)
	require(n > 0, 403, "Нет доступа")
	s.commit(tx, map[int]bool{u.ID: true}, map[string]int{"mute": chat})
	send(w, true)
}
