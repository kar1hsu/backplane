CREATE TABLE sys_user (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username VARCHAR(64) NOT NULL,
    password VARCHAR(128) NOT NULL,
    nickname VARCHAR(64),
    avatar VARCHAR(255),
    email VARCHAR(128),
    phone VARCHAR(20),
    status INTEGER DEFAULT 1,
    token_version INTEGER DEFAULT 0,
    revision INTEGER NOT NULL DEFAULT 1,
    last_login_at DATETIME,
    last_login_ip VARCHAR(64),
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME
);

-- +statement
CREATE INDEX idx_sys_user_created_at ON sys_user (created_at);

-- +statement
CREATE INDEX idx_sys_user_deleted_at ON sys_user (deleted_at);

-- +statement
CREATE UNIQUE INDEX idx_sys_user_username ON sys_user (username);

-- +statement
CREATE TABLE sys_role (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name VARCHAR(64) NOT NULL,
    code VARCHAR(64) NOT NULL,
    sort INTEGER DEFAULT 0,
    status INTEGER DEFAULT 1,
    remark VARCHAR(255),
    revision INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME
);

-- +statement
CREATE INDEX idx_sys_role_created_at ON sys_role (created_at);

-- +statement
CREATE INDEX idx_sys_role_deleted_at ON sys_role (deleted_at);

-- +statement
CREATE UNIQUE INDEX idx_sys_role_code ON sys_role (code);

-- +statement
CREATE TABLE sys_menu (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id INTEGER DEFAULT 0,
    name VARCHAR(64) NOT NULL,
    path VARCHAR(255),
    icon VARCHAR(64),
    sort INTEGER DEFAULT 0,
    type INTEGER,
    permission VARCHAR(128),
    visible INTEGER DEFAULT 1,
    status INTEGER DEFAULT 1,
    revision INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME
);

-- +statement
CREATE INDEX idx_sys_menu_created_at ON sys_menu (created_at);

-- +statement
CREATE INDEX idx_sys_menu_deleted_at ON sys_menu (deleted_at);

-- +statement
CREATE TABLE sys_api (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    path VARCHAR(255) NOT NULL,
    method VARCHAR(16) NOT NULL,
    "group" VARCHAR(64),
    description VARCHAR(255),
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME
);

-- +statement
CREATE INDEX idx_sys_api_created_at ON sys_api (created_at);

-- +statement
CREATE INDEX idx_sys_api_deleted_at ON sys_api (deleted_at);

-- +statement
CREATE TABLE sys_dictionary (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(64) NOT NULL,
    description VARCHAR(256) NOT NULL,
    enabled BOOLEAN NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    created_at DATETIME,
    updated_at DATETIME
);

-- +statement
CREATE UNIQUE INDEX idx_sys_dictionary_code ON sys_dictionary (code);

-- +statement
CREATE TABLE sys_dictionary_item (
    dictionary_id INTEGER NOT NULL,
    value TEXT COLLATE BINARY NOT NULL,
    label VARCHAR(64) NOT NULL,
    sort INTEGER NOT NULL,
    enabled BOOLEAN NOT NULL,
    PRIMARY KEY (dictionary_id, value),
    CONSTRAINT fk_sys_dictionary_items FOREIGN KEY (dictionary_id) REFERENCES sys_dictionary (id) ON DELETE CASCADE
);

-- +statement
CREATE TABLE sys_config (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    "group" VARCHAR(64),
    "key" VARCHAR(128) NOT NULL,
    name VARCHAR(128),
    value TEXT,
    type VARCHAR(16) DEFAULT 'string',
    dictionary_id INTEGER,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    revision BIGINT NOT NULL DEFAULT 1,
    editable BOOLEAN DEFAULT TRUE,
    builtin BOOLEAN DEFAULT FALSE,
    sort INTEGER DEFAULT 0,
    remark VARCHAR(255),
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME,
    CONSTRAINT fk_config_dictionary FOREIGN KEY (dictionary_id) REFERENCES sys_dictionary (id) ON DELETE RESTRICT
);

-- +statement
CREATE INDEX idx_sys_config_created_at ON sys_config (created_at);

-- +statement
CREATE INDEX idx_sys_config_deleted_at ON sys_config (deleted_at);

-- +statement
CREATE INDEX idx_sys_config_group ON sys_config ("group");

-- +statement
CREATE UNIQUE INDEX idx_sys_config_key ON sys_config ("key");

-- +statement
CREATE INDEX idx_sys_config_dictionary ON sys_config (dictionary_id);

-- +statement
CREATE TABLE sys_operation_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind VARCHAR(16) NOT NULL DEFAULT 'operation',
    changes TEXT,
    trace_id VARCHAR(32),
    user_id INTEGER,
    username VARCHAR(64),
    role_codes VARCHAR(255),
    module VARCHAR(64),
    action VARCHAR(128),
    method VARCHAR(16),
    route VARCHAR(255),
    path VARCHAR(255),
    target_id VARCHAR(64),
    req_params TEXT,
    resp_params TEXT,
    status INTEGER,
    biz_code INTEGER,
    success BOOLEAN,
    error_msg TEXT,
    client_ip VARCHAR(64),
    user_agent VARCHAR(255),
    latency_ms BIGINT,
    created_at DATETIME,
    updated_at DATETIME,
    deleted_at DATETIME
);

-- +statement
CREATE INDEX idx_sys_operation_log_kind_id ON sys_operation_log (kind, id);

-- +statement
CREATE INDEX idx_sys_operation_log_created_at ON sys_operation_log (created_at);

-- +statement
CREATE INDEX idx_sys_operation_log_deleted_at ON sys_operation_log (deleted_at);

-- +statement
CREATE INDEX idx_sys_operation_log_user_id ON sys_operation_log (user_id);

-- +statement
CREATE INDEX idx_sys_operation_log_module ON sys_operation_log (module);

-- +statement
CREATE INDEX idx_sys_operation_log_success ON sys_operation_log (success);

-- +statement
CREATE INDEX idx_sys_operation_log_client_ip ON sys_operation_log (client_ip);

-- +statement
CREATE TABLE sys_user_role (
    sys_user_id INTEGER NOT NULL,
    sys_role_id INTEGER NOT NULL,
    PRIMARY KEY (sys_user_id, sys_role_id),
    CONSTRAINT fk_sys_user_role_sys_user FOREIGN KEY (sys_user_id) REFERENCES sys_user (id),
    CONSTRAINT fk_sys_user_role_sys_role FOREIGN KEY (sys_role_id) REFERENCES sys_role (id)
);

-- +statement
CREATE TABLE sys_role_menu (
    sys_role_id INTEGER NOT NULL,
    sys_menu_id INTEGER NOT NULL,
    PRIMARY KEY (sys_role_id, sys_menu_id),
    CONSTRAINT fk_sys_role_menu_sys_role FOREIGN KEY (sys_role_id) REFERENCES sys_role (id),
    CONSTRAINT fk_sys_role_menu_sys_menu FOREIGN KEY (sys_menu_id) REFERENCES sys_menu (id)
);

-- +statement
CREATE TABLE sys_menu_api (
    sys_menu_id INTEGER NOT NULL,
    sys_api_id INTEGER NOT NULL,
    PRIMARY KEY (sys_menu_id, sys_api_id),
    CONSTRAINT fk_sys_menu_api_sys_menu FOREIGN KEY (sys_menu_id) REFERENCES sys_menu (id),
    CONSTRAINT fk_sys_menu_api_sys_api FOREIGN KEY (sys_api_id) REFERENCES sys_api (id)
);

-- +statement
CREATE TABLE casbin_rule (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ptype VARCHAR(100),
    v0 VARCHAR(64),
    v1 VARCHAR(255),
    v2 VARCHAR(16),
    v3 VARCHAR(100),
    v4 VARCHAR(100),
    v5 VARCHAR(100)
);

-- +statement
CREATE UNIQUE INDEX idx_casbin_rule ON casbin_rule (ptype, v0, v1, v2, v3, v4, v5);
