CREATE TEMP TABLE sessions (
  id bigint PRIMARY KEY, created_at timestamptz, updated_at timestamptz, score int,
  message_ids text, tool_ids text, questions text, model_ids text, client_ua text, deleted_at bigint DEFAULT 0
) ON COMMIT DROP;
CREATE TEMP TABLE messages (
  id bigint PRIMARY KEY, message text, model_id text, created_at timestamptz, deleted_at bigint DEFAULT 0
) ON COMMIT DROP;
INSERT INTO messages(id, message) VALUES
  (1, json_build_object('role','user','content', repeat('问',255) || '🚀' || repeat('long ',40000))::text),
  (2, json_build_object('role','user','content', repeat('问',255) || '🚀')::text),
  (3, '{"role":"user","content":[{"type":"image_url"},{"type":"text","text":""},{"type":"text","text":" 保留空白 "},{"type":"text","text":"忽略"}]}'),
  (4, '{"role":"user","content":[{"type":"image_url"}]}');
INSERT INTO sessions(id, questions) VALUES (1,'[1,3]'), (2,'[2]'), (3,'[3]'), (4,'[4]'), (5,'[]');
