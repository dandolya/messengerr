package main

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

func (s *server) members(w http.ResponseWriter, r *http.Request, u session) {
	rows, e := s.db.Query(`SELECT name,coalesce(c.owner=m.uid,false) FROM members m JOIN users ON users.id=m.uid
 JOIN chats c ON c.id=m.chat WHERE m.chat=$1 AND EXISTS(SELECT FROM members WHERE chat=$1 AND uid=$2) ORDER BY 2 DESC,m.join_order`, chatID(r), u.ID)
	check(e)
	defer rows.Close()
	type member struct {
		Name  string
		Admin bool
	}
	var list []member
	for rows.Next() {
		var v member
		check(rows.Scan(&v.Name, &v.Admin))
		list = append(list, v)
	}
	check(rows.Err())
	require(len(list) > 0, 403, "Нет доступа")
	send(w, list)
}

func lockChat(tx *sql.Tx, id, uid int, admin bool) map[int]bool {
	var owner int
	e := tx.QueryRow("SELECT coalesce(owner,0) FROM chats WHERE id=$1 FOR UPDATE", id).Scan(&owner)
	require(e != sql.ErrNoRows, 403, "Нет доступа")
	check(e)
	require(!admin || owner == uid, 403, "Только администратор может менять состав группы")
	rows, e := tx.Query("SELECT uid FROM members WHERE chat=$1", id)
	check(e)
	defer rows.Close()
	ids := map[int]bool{}
	for rows.Next() {
		var i int
		check(rows.Scan(&i))
		ids[i] = true
	}
	check(rows.Err())
	require(ids[uid], 403, "Нет доступа")
	return ids
}

func (s *server) change(w http.ResponseWriter, r *http.Request, u session) {
	id := chatID(r)
	var in struct{ Name string }
	decode(w, r, &in)
	tx, err := s.db.Begin()
	check(err)
	defer tx.Rollback()
	ids := lockChat(tx, id, u.ID, true)
	name := normalize(in.Name)
	target := lookup(tx, name)
	var added []string
	var body string
	switch r.Method {
	case http.MethodPost:
		require(!ids[target], 409, "Этот пользователь уже в группе")
		_, err = tx.Exec("INSERT INTO members(chat,uid) VALUES($1,$2)", id, target)
		ids[target] = true
		added = []string{name}
	case http.MethodDelete:
		require(target != u.ID && ids[target], 400, "Нельзя удалить этого участника")
		_, err = tx.Exec("DELETE FROM members WHERE chat=$1 AND uid=$2", id, target)
		body = "@" + u.Name + " удалил @" + name + " из группы"
	case http.MethodPut:
		require(target != u.ID && ids[target], 400, "Выберите другого участника группы")
		_, err = tx.Exec("UPDATE chats SET owner=$2 WHERE id=$1", id, target)
		body = "@" + u.Name + " передал права администратора @" + name
	}
	check(err)
	s.commitMembership(tx, ids, id, u, added, body)
	send(w, true)
}

func (s *server) leave(w http.ResponseWriter, r *http.Request, u session) {
	id := chatID(r)
	tx, err := s.db.Begin()
	check(err)
	defer tx.Rollback()
	ids := lockChat(tx, id, u.ID, false)
	var owner sql.NullInt64
	check(tx.QueryRow("SELECT owner FROM chats WHERE id=$1", id).Scan(&owner))
	require(owner.Valid, 400, "Выйти можно только из группы")
	_, err = tx.Exec("DELETE FROM members WHERE chat=$1 AND uid=$2", id, u.ID)
	check(err)
	body := "@" + u.Name + " вышел из группы"
	if int(owner.Int64) == u.ID && len(ids) > 1 {
		var successor int
		var name string
		check(tx.QueryRow(`SELECT uid,name FROM members JOIN users ON users.id=uid
 WHERE chat=$1 ORDER BY join_order LIMIT 1`, id).Scan(&successor, &name))
		_, err = tx.Exec("UPDATE chats SET owner=$2 WHERE id=$1", id, successor)
		check(err)
		body += ". Новый администратор — @" + name
	}
	s.commitMembership(tx, ids, id, u, nil, body)
	send(w, true)
}

// The outgoing member also needs a refresh to remove the chat from their list.
func (s *server) commitMembership(tx *sql.Tx, ids map[int]bool, id int, actor session, added []string, body string) {
	event := map[string]any{"refresh": id}
	if len(added) > 0 {
		body = "@" + actor.Name + " добавил в группу @" + strings.Join(added, ", @")
		event["added"] = added
	}
	if body != "" {
		_, err := tx.Exec("INSERT INTO messages(chat,sender,body,sent,system_event) VALUES($1,$2,$3,$4,true)", id, actor.ID, body, time.Now().UnixMilli())
		check(err)
		event["actor"] = actor.Name
		event["body"] = body
	}
	s.commit(tx, ids, event)
}
