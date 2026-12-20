CREATE TABLE IF NOT EXISTS users(
 id SERIAL PRIMARY KEY, name TEXT UNIQUE NOT NULL, hash BYTEA NOT NULL
);
CREATE TABLE IF NOT EXISTS chats(
 id SERIAL PRIMARY KEY, title TEXT NOT NULL, owner INTEGER REFERENCES users,
 pair TEXT UNIQUE,
 CHECK ((pair IS NULL) != (owner IS NULL))
);
CREATE TABLE IF NOT EXISTS members(
 chat INTEGER REFERENCES chats, uid INTEGER REFERENCES users,
 PRIMARY KEY(chat,uid)
);
ALTER TABLE members ADD COLUMN IF NOT EXISTS join_order bigint GENERATED ALWAYS AS IDENTITY;
CREATE INDEX IF NOT EXISTS by_user ON members(uid,chat);
CREATE TABLE IF NOT EXISTS messages(
 id SERIAL PRIMARY KEY, chat INTEGER NOT NULL REFERENCES chats,
 sender INTEGER NOT NULL REFERENCES users, body TEXT NOT NULL, sent BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS history ON messages(chat,id);

ALTER TABLE members ADD COLUMN IF NOT EXISTS muted boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS last_read integer NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS system_event boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS edited boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS deleted boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS reply integer REFERENCES messages,
 ADD COLUMN IF NOT EXISTS filename text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS storage text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS media text NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS sender_time ON messages(sender,sent);
CREATE TABLE IF NOT EXISTS reactions(
 message integer REFERENCES messages ON DELETE CASCADE,
 uid integer REFERENCES users, emoji text NOT NULL,
 PRIMARY KEY(message,uid)
);

CREATE OR REPLACE VIEW timeline AS
 SELECT m.id,m.chat,u.name,m.body,m.sent,m.edited,m.deleted,m.filename,m.media,
 CASE WHEN p.id IS NOT NULL THEN json_build_object('ID',p.id,'Author',a.name,
 'Body',CASE WHEN p.deleted THEN 'Сообщение удалено' ELSE left(coalesce(nullif(p.body,''),p.filename),120) END) END AS quote,
 (SELECT json_object_agg(ru.name,r.emoji) FROM reactions r JOIN users ru ON ru.id=r.uid WHERE r.message=m.id) AS votes, m.system_event
 FROM messages m JOIN users u ON u.id=m.sender
 LEFT JOIN messages p ON m.reply=p.id AND p.chat=m.chat LEFT JOIN users a ON a.id=p.sender;
