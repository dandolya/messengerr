package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type chat struct {
	ID           int
	Title        string
	Group, Admin bool
	Preview      string
	Muted        bool
	Unread       int
	Readers      json.RawMessage
	Sent         int64
}

func (s *server) list(w http.ResponseWriter, r *http.Request, u session) {
	rows, e := s.db.Query(`
 SELECT c.id, coalesce(peer.name, c.title), c.owner IS NOT NULL,
        coalesce(c.owner = $1, false), coalesce(lastmsg.preview, ''), coalesce(lastmsg.sent, 0), me.muted,
        (SELECT count(*) FROM messages
         WHERE chat = c.id AND id > me.last_read AND sender <> me.uid AND NOT deleted),
        (SELECT json_object_agg(u.name, x.last_read)
         FROM members x JOIN users u ON u.id = x.uid WHERE x.chat = c.id)
 FROM members me JOIN chats c ON c.id = me.chat
 LEFT JOIN members other ON c.pair IS NOT NULL AND other.chat = c.id AND other.uid <> me.uid
 LEFT JOIN users peer ON peer.id = other.uid
 LEFT JOIN LATERAL (
     SELECT id, sent, CASE WHEN deleted THEN 'Сообщение удалено'
       ELSE left(coalesce(nullif(body, ''), filename), 120) END AS preview
     FROM messages WHERE chat = c.id ORDER BY id DESC LIMIT 1
 ) lastmsg ON true
 WHERE me.uid = $1
 ORDER BY lastmsg.id DESC NULLS LAST, c.id DESC`, u.ID)
	check(e)
	defer rows.Close()
	chats := []chat{}
	for rows.Next() {
		var c chat
		var readers []byte
		check(rows.Scan(&c.ID, &c.Title, &c.Group, &c.Admin, &c.Preview, &c.Sent, &c.Muted, &c.Unread, &readers))
		c.Readers = readers
		chats = append(chats, c)
	}
	check(rows.Err())
	send(w, map[string]any{"name": u.Name, "chats": chats})
}

func lookup(tx *sql.Tx, name string) int {
	var id int
	e := tx.QueryRow("SELECT id FROM users WHERE name=$1", normalize(name)).Scan(&id)
	require(e != sql.ErrNoRows, 404, "Пользователь @"+normalize(name)+" не найден")
	check(e)
	return id
}

func (s *server) create(w http.ResponseWriter, r *http.Request, u session) {
	var in struct {
		Group bool
		Title string
		Names []string
	}
	decode(w, r, &in)
	title := strings.TrimSpace(in.Title)
	require(len(in.Names) <= 50, 400, "Добавьте до 50 участников за раз")
	tx, e := s.db.Begin()
	check(e)
	defer tx.Rollback()
	ids := map[int]bool{u.ID: true}
	order := []int{u.ID}
	var added []string
	for _, name := range in.Names {
		uid := lookup(tx, name)
		if !ids[uid] {
			order = append(order, uid)
			added = append(added, normalize(name))
		}
		ids[uid] = true
	}
	var id int
	if in.Group {
		require(len([]rune(title)) >= 1 && len([]rune(title)) <= 80, 400, "Название должно содержать от 1 до 80 символов")
		check(tx.QueryRow("INSERT INTO chats(title,owner) VALUES($1,$2) RETURNING id", title, u.ID).Scan(&id))
	} else {
		require(len(in.Names) == 1 && len(ids) == 2, 400, "Укажите логин собеседника")
		other := order[1]
		pair := fmt.Sprintf("%d:%d", min(other, u.ID), max(other, u.ID))
		check(tx.QueryRow("INSERT INTO chats(title,pair) VALUES('',$1) ON CONFLICT(pair) DO UPDATE SET pair=excluded.pair RETURNING id", pair).Scan(&id))
	}
	for _, uid := range order {
		_, e = tx.Exec("INSERT INTO members(chat,uid) VALUES($1,$2) ON CONFLICT DO NOTHING", id, uid)
		check(e)
	}
	if !in.Group {
		added = nil
	}
	s.commitMembership(tx, ids, id, u, added, "")
	send(w, id)
}

func (s *server) history(w http.ResponseWriter, r *http.Request, u session) {
	id := chatID(r)
	q := r.URL.Query()
	limit := 40
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		require(err == nil && n > 0 && n <= 40, 400, "Размер страницы от 1 до 40")
		limit = n
	}
	before := 0
	if q.Has("before") {
		v, e := strconv.Atoi(q.Get("before"))
		require(e == nil && v > 0, 400, "Некорректный курсор")
		before = v
	}
	var allowed bool
	check(s.db.QueryRow("SELECT EXISTS(SELECT FROM members WHERE chat=$1 AND uid=$2)", id, u.ID).Scan(&allowed))
	require(allowed, 403, "Нет доступа к чату")
	rows, e := s.db.Query(messageQuery+` AS m
 WHERE m.chat=$1 AND ($2::bigint=0 OR m.id<$2) AND ($3='' OR (NOT deleted AND strpos(lower(body||' '||filename),lower($3))>0))
 AND EXISTS(SELECT FROM members WHERE chat=$1 AND uid=$4)
 ORDER BY m.id DESC LIMIT $5`, id, before, q.Get("q"), u.ID, limit+1)
	check(e)
	defer rows.Close()
	list := []message{}
	for rows.Next() {
		list = append(list, scanMessage(rows))
	}
	check(rows.Err())
	send(w, map[string]any{"more": len(list) > limit, "messages": list[:min(limit, len(list))]})
}
