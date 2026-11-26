-- The migration binds a bcrypt hash generated from the installation password.
INSERT INTO sys_user (username, password, nickname, avatar, email, phone, status, token_version, created_at, updated_at)
VALUES ('admin', ?, '管理员', '', '', '', 1, 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
