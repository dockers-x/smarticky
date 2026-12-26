package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

var errConflict = errors.New("版本冲突")
var errLogin = errors.New("请检查账号密码或重新登录")
var errAccount = errors.New("此笔记库已绑定其他账号或服务器，未传输笔记")

type remote struct{ Server, Token string }

var transport = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func endpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", errors.New("请输入完整的服务器地址")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return "", errors.New("远程服务器必须使用 HTTPS")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
func (r remote) request(ctx context.Context, method, path string, body, out any) error {
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, r.Server+"/api/"+path, &data)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.Token != "" {
		req.Header.Set("Authorization", "Bearer "+r.Token)
	}
	res, err := transport.Do(req)
	if err != nil {
		return errors.New("暂时无法连接，稍后自动重试")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return errLogin
	case 409:
		return errConflict
	case 200:
	default:
		return fmt.Errorf("服务端返回 %d，请检查地址和版本", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return errors.New("无法识别服务端响应")
	}
	return nil
}
func login(ctx context.Context, server, name, pass string) (remote, error) {
	addr, err := endpoint(server)
	if err != nil {
		return remote{}, err
	}
	r := remote{Server: addr}
	var resp struct {
		Token string `json:"token"`
	}
	if err := r.request(ctx, "POST", "auth/login", map[string]string{"username": strings.TrimSpace(name), "password": pass}, &resp); err != nil {
		return remote{}, err
	}
	if resp.Token == "" {
		return remote{}, errLogin
	}
	r.Token = resp.Token
	return r, nil
}

type manifest struct {
	User     int               `json:"user_id"`
	Created  string            `json:"created_at"`
	Versions map[string]string `json:"versions"`
}

func (l *library) bind(server string, m manifest) error {
	if m.User <= 0 || m.Created == "" || m.Versions == nil {
		return errors.New("服务器不支持双向同步")
	}
	key := fmt.Sprintf("%s\n%d\n%s", server, m.User, m.Created)
	if _, err := l.Exec(`INSERT OR IGNORE INTO binding(singleton,account) VALUES(1,?)`, key); err != nil {
		return err
	}
	var owner string
	if err := l.QueryRow(`SELECT account FROM binding`).Scan(&owner); err != nil {
		return err
	}
	if owner != key {
		return errAccount
	}
	return nil
}

// Snapshot exactly one outstanding payload per note before network I/O.
// If the reply is lost, replay that payload even if newer local edits exist.
func (l *library) pending(id string) (document, error) {
	tx, err := l.Begin()
	if err != nil {
		return document{}, err
	}
	defer tx.Rollback()
	var d document
	var sent []byte
	err = tx.QueryRow(`SELECT id,title,content,version,sent FROM notes WHERE id=? AND dirty AND NOT held`, id).Scan(&d.ID, &d.Title, &d.Content, &d.Version, &sent)
	if err != nil {
		return d, err
	}
	if sent != nil {
		err = json.Unmarshal(sent, &d)
		return d, err
	}
	sent, err = json.Marshal(d)
	if err != nil {
		return d, err
	}
	if _, err = tx.Exec(`UPDATE notes SET sent=? WHERE id=?`, sent, id); err != nil {
		return d, err
	}
	return d, tx.Commit()
}

func (l *library) push(ctx context.Context, r remote, id string) error {
	d, err := l.pending(id)
	if err != nil {
		return err
	}
	var ack document
	err = r.request(ctx, "PUT", "sync/write", d, &ack)
	if errors.Is(err, errConflict) {
		// Give the local branch its own key. It is never silently uploaded, even
		// when the original has been protected or permanently removed.
		_, err = l.Exec(`UPDATE notes SET id=?,held=1,sent=NULL,version='' WHERE id=?`, uuid.NewString(), id)
		if err != nil {
			return err
		}
		return errConflict
	}
	if err != nil {
		return err
	}
	if ack.ID != id || ack.Version == "" || ack.Title != d.Title || ack.Content != d.Content {
		return errors.New("上传回执不完整")
	}
	_, err = l.Exec(`UPDATE notes SET version=?,sent=NULL,dirty=(title<>? OR content<>?) WHERE id=?`, ack.Version, d.Title, d.Content, id)
	return err
}

func (l *library) pull(ctx context.Context, r remote, ids []string) error {
	var docs []document
	if err := r.request(ctx, "POST", "sync/read", map[string]any{"ids": ids}, &docs); err != nil {
		return err
	}
	tx, err := l.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range docs {
		at, err := time.Parse(time.RFC3339Nano, d.Version)
		if err != nil || !slices.Contains(ids, d.ID) {
			return errors.New("下载记录无效")
		}
		_, err = tx.Exec(`INSERT INTO notes(id,title,content,version,changed,dirty) VALUES(?,?,?,?,?,0)
 ON CONFLICT(id) DO UPDATE SET title=excluded.title,content=excluded.content,version=excluded.version,changed=excluded.changed,rev=rev+1,held=0 WHERE NOT dirty`, d.ID, d.Title, d.Content, d.Version, at.UnixNano())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (l *library) reconcile(ctx context.Context, r remote) error {
	var m manifest
	if err := r.request(ctx, "GET", "sync/manifest", nil, &m); err != nil {
		return err
	}
	if err := l.bind(r.Server, m); err != nil {
		return err
	}
	rows, err := l.Query(`SELECT id,version,dirty,held FROM notes`)
	if err != nil {
		return err
	}
	var send, missing []string
	for rows.Next() {
		var id, v string
		var dirty, held bool
		if err := rows.Scan(&id, &v, &dirty, &held); err != nil {
			rows.Close()
			return err
		}
		server, ok := m.Versions[id]
		switch {
		case !ok && v != "":
			if !held {
				missing = append(missing, id)
			}
		case held: // restore clean copies only if they return to the manifest
		case dirty:
			send = append(send, id)
			delete(m.Versions, id)
		case server == v:
			delete(m.Versions, id)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range missing {
		if _, err = l.Exec(`UPDATE notes SET held=1 WHERE id=?`, id); err != nil {
			return err
		}
	}
	for _, id := range send {
		if err = l.push(ctx, r, id); errors.Is(err, errConflict) {
			m.Versions[id] = "" // Fetch the winning branch in this same round.
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	for ids := range slices.Chunk(slices.Sorted(maps.Keys(m.Versions)), 64) {
		if err = l.pull(ctx, r, ids); err != nil {
			return err
		}
	}
	return nil
}
