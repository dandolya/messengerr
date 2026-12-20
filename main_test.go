package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMessenger(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	base, e := sql.Open("pgx", dsn)
	check(e)
	defer base.Close()
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	_, e = base.Exec("CREATE SCHEMA " + name)
	check(e)
	defer base.Exec("DROP SCHEMA " + name + " CASCADE")
	uri, e := url.Parse(dsn)
	check(e)
	q := uri.Query()
	q.Set("search_path", name)
	uri.RawQuery = q.Encode()
	s := openDB(uri.String())
	defer s.db.Close()
	s.uploads = t.TempDir()
	s.sendLimit = 100
	srv := httptest.NewServer(s.routes())
	defer srv.Close()
	cookies := map[string]string{}
	call := func(who, method, path, body string, status int, out any) {
		t.Helper()
		req, e := http.NewRequest(method, srv.URL+"/api/"+path, strings.NewReader(body))
		check(e)
		req.Header.Set("Cookie", cookies[who])
		res, e := http.DefaultClient.Do(req)
		check(e)
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s %s: %d want %d", who, path, res.StatusCode, status)
		}
		for _, c := range res.Cookies() {
			cookies[who] = c.Name + "=" + c.Value
		}
		if out != nil {
			check(json.NewDecoder(res.Body).Decode(out))
		}
	}
	call("", "GET", "chats", "", 401, nil)
	call("removed", "POST", "register", `{"name":"removed","password":"testing123"}`, 200, nil)
	_, e = s.db.Exec("DELETE FROM users WHERE name='removed'")
	check(e)
	call("removed", "GET", "chats", "", 401, nil)
	for _, who := range []string{"anna", "boris", "clara"} {
		call(who, "POST", "register", fmt.Sprintf(`{"name":"%s","password":"testing123"}`, who), 200, nil)
	}
	call("anna", "POST", "login", `{"name":"anna","password":"wrong123"}`, 401, nil)
	call("anna", "POST", "login", `{"name":"anna","password":"testing123"}`, 200, nil)
	var a, b, g int
	call("anna", "POST", "chats", `{"names":["boris"]}`, 200, &a)
	call("boris", "POST", "chats", `{"names":["anna"]}`, 200, &b)
	if a != b {
		t.Fatal("duplicate direct chat")
	}
	call("anna", "POST", fmt.Sprintf("chats/%d/members", a), `{"name":"clara"}`, 403, nil)
	call("anna", "POST", "chats", `{"group":true,"title":"Группа","names":["boris"]}`, 200, &g)
	path := fmt.Sprintf("chats/%d/", g)
	members, msg := path+"members", path+"messages"
	call("boris", "POST", members, `{"name":"clara"}`, 403, nil)
	call("anna", "POST", members, `{"name":"clara"}`, 200, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn, _, e := websocket.Dial(ctx, "ws"+srv.URL[4:]+"/api/live", &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookies["clara"]}}})
	check(e)
	defer conn.CloseNow()
	var signal map[string]any
	check(wsjson.Read(ctx, conn, &signal))
	var got, want message
	call("anna", "POST", msg, `{"body":"Привет 100%"}`, 200, &want)
	check(wsjson.Read(ctx, conn, &got))
	if !reflect.DeepEqual(got, want) || got.ID == 0 {
		t.Fatal("websocket delivery")
	}
	call("anna", "DELETE", members, `{"name":"clara"}`, 200, nil)
	check(wsjson.Read(ctx, conn, &signal))
	call("clara", "GET", msg, "", 403, nil)
	call("clara", "POST", msg, `{"body":"no"}`, 403, nil)
	for i := range 40 {
		call("boris", "POST", msg, fmt.Sprintf(`{"body":"msg%d"}`, i), 200, nil)
	}
	var page struct {
		Messages []message
		More     bool
	}
	call("anna", "GET", msg, "", 200, &page)
	if !page.More || len(page.Messages) != 40 {
		t.Fatal("first page")
	}
	call("anna", "GET", fmt.Sprintf("%s?before=%d", msg, page.Messages[39].ID), "", 200, &page)
	if page.More || len(page.Messages) != 4 || !reflect.DeepEqual(page.Messages[1], want) {
		t.Fatal("second page")
	}
	if !page.Messages[0].System || !strings.Contains(page.Messages[0].Body, "удалил @clara") {
		t.Fatal("removal event")
	}
	event := page.Messages[2]
	if !event.System || !strings.Contains(event.Body, "@clara") {
		t.Fatal("membership event")
	}
	call("anna", "DELETE", fmt.Sprintf("%s/%d", msg, event.ID), "", 404, nil)
	call("boris", "GET", msg+"?q="+url.QueryEscape("прИвет 100%"), "", 200, &page)
	if len(page.Messages) != 1 || !reflect.DeepEqual(page.Messages[0], want) {
		t.Fatal("literal search")
	}
	call("anna", "POST", "chats", `{"names":["clara"]}`, 200, &a)
	check(wsjson.Read(ctx, conn, &signal))
	call("anna", "POST", fmt.Sprintf("chats/%d/messages", a), `{"body":"direct"}`, 200, nil)
	check(wsjson.Read(ctx, conn, &got))
	if got.Chat != a {
		t.Fatal("removed member received group message")
	}

	item := fmt.Sprintf("%s/%d", msg, want.ID)
	call("boris", "PATCH", item, `{"body":"bad"}`, 403, nil)
	call("clara", "PUT", item+"/reaction", `{"emoji":"👍"}`, 403, nil)
	call("anna", "PATCH", item, `{"body":"Привет @boris"}`, 200, &got)
	if !got.Edited || got.Body != "Привет @boris" {
		t.Fatal("edit")
	}
	call("boris", "PUT", item+"/reaction", `{"emoji":"👍"}`, 200, &got)
	if !strings.Contains(string(got.Votes), "boris") {
		t.Fatal("reaction")
	}
	call("boris", "PUT", item+"/reaction", `{"emoji":""}`, 200, &got)
	if len(got.Votes) > 0 && string(got.Votes) != "null" {
		t.Fatal("remove reaction")
	}
	call("anna", "POST", msg, fmt.Sprintf(`{"body":"reply","reply":%d}`, want.ID), 200, &got)
	if !strings.Contains(string(got.Quote), "@boris") {
		t.Fatal("quote")
	}
	call("anna", "POST", fmt.Sprintf("chats/%d/messages", a), fmt.Sprintf(`{"body":"reply","reply":%d}`, want.ID), 400, nil)
	call("boris", "PUT", path+"read", fmt.Sprintf(`{"id":%d}`, got.ID), 200, nil)
	call("boris", "PUT", path+"mute", `{"muted":true}`, 200, nil)
	var account struct{ Chats []chat }
	call("boris", "GET", "chats", "", 200, &account)
	if account.Chats[0].ID != g || !account.Chats[0].Muted || account.Chats[0].Unread != 0 {
		t.Fatal("mute and read")
	}
	call("anna", "DELETE", item, "", 200, &got)
	if !got.Deleted || got.Body != "" {
		t.Fatal("deletion")
	}
	call("boris", "GET", msg+"?q=reply", "", 200, &page)
	if len(page.Messages) != 1 || strings.Contains(string(page.Messages[0].Quote), "@boris") {
		t.Fatal("deleted quote")
	}

	var data bytes.Buffer
	writer := multipart.NewWriter(&data)
	part, e := writer.CreateFormFile("file", "notes.txt")
	check(e)
	_, e = io.WriteString(part, "hello")
	check(e)
	check(writer.Close())
	req, e := http.NewRequest("POST", srv.URL+"/api/"+msg, &data)
	check(e)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Cookie", cookies["anna"])
	res, e := http.DefaultClient.Do(req)
	check(e)
	defer res.Body.Close()
	check(json.NewDecoder(res.Body).Decode(&got))
	if res.StatusCode != 200 || got.Filename != "notes.txt" {
		t.Fatal("upload")
	}
	file := fmt.Sprintf("%s/%d", msg, got.ID)
	call("boris", "GET", file+"/file", "", 200, nil)
	call("clara", "GET", file+"/file", "", 404, nil)
	call("anna", "DELETE", file, "", 200, nil)
	call("anna", "GET", file+"/file", "", 404, nil)
	call("anna", "GET", msg+"?limit=3", "", 200, &page)
	if !page.More || len(page.Messages) != 3 {
		t.Fatal("custom page size")
	}
	call("anna", "GET", msg+"?limit=41", "", 400, nil)
	call("anna", "DELETE", fmt.Sprintf("chats/%d/members/me", a), "", 400, nil)
	call("boris", "PUT", path+"owner", `{"name":"boris"}`, 403, nil)
	call("anna", "PUT", path+"owner", `{"name":"clara"}`, 400, nil)
	call("anna", "PUT", path+"owner", `{"name":"boris"}`, 200, nil)
	call("anna", "POST", members, `{"name":"clara"}`, 403, nil)
	call("boris", "POST", members, `{"name":"clara"}`, 200, nil)
	call("anna", "DELETE", members+"/me", "", 200, nil)
	call("anna", "GET", msg, "", 403, nil)
	call("boris", "POST", members, `{"name":"anna"}`, 200, nil)
	call("boris", "DELETE", members+"/me", "", 200, nil)
	call("clara", "GET", msg, "", 200, &page)
	if !strings.Contains(page.Messages[0].Body, "Новый администратор — @clara") {
		t.Fatal("oldest continuous member must become admin")
	}
	call("clara", "DELETE", members, `{"name":"anna"}`, 200, nil)
	call("clara", "DELETE", members+"/me", "", 200, nil)
	call("clara", "GET", msg, "", 403, nil)
	// A fresh user has an empty window.
	s.sendLimit = 2
	direct := fmt.Sprintf("chats/%d/messages", a)
	for _, code := range []int{200, 200, 429} {
		call("clara", "POST", direct, `{"body":"test"}`, code, nil)
	}
}
