-- Adopt the existing GORM schema in place, or create it on a fresh installation.
CREATE TABLE IF NOT EXISTS sys_user (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    password VARCHAR(128) NOT NULL,
    nickname VARCHAR(64),
    avatar VARCHAR(255),
    email VARCHAR(128),
    phone VARCHAR(20),
    status TINYINT DEFAULT 1,
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_role (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    code VARCHAR(64) NOT NULL,
    sort BIGINT DEFAULT 0,
    status TINYINT DEFAULT 1,
    remark VARCHAR(255),
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_menu (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    parent_id BIGINT UNSIGNED DEFAULT 0,
    name VARCHAR(64) NOT NULL,
    path VARCHAR(255),
    component VARCHAR(255),
    icon VARCHAR(64),
    sort BIGINT DEFAULT 0,
    type TINYINT,
    permission VARCHAR(128),
    visible TINYINT DEFAULT 1,
    status TINYINT DEFAULT 1,
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_api (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    path VARCHAR(255) NOT NULL,
    method VARCHAR(16) NOT NULL,
    `group` VARCHAR(64),
    description VARCHAR(255),
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_config (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `group` VARCHAR(64),
    `key` VARCHAR(128) NOT NULL,
    name VARCHAR(128),
    value TEXT,
    type VARCHAR(16) DEFAULT 'string',
    options TEXT,
    is_public BOOLEAN DEFAULT FALSE,
    editable BOOLEAN DEFAULT TRUE,
    builtin BOOLEAN DEFAULT FALSE,
    sort BIGINT DEFAULT 0,
    remark VARCHAR(255),
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_operation_log (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    trace_id VARCHAR(32),
    user_id BIGINT UNSIGNED,
    username VARCHAR(64),
    role_codes VARCHAR(255),
    module VARCHAR(64),
    action VARCHAR(128),
    method VARCHAR(16),
    route VARCHAR(255),
    path VARCHAR(255),
    target_id VARCHAR(64),
    req_params TEXT,
    status BIGINT,
    biz_code BIGINT,
    success BOOLEAN,
    error_msg TEXT,
    client_ip VARCHAR(64),
    user_agent VARCHAR(255),
    latency_ms BIGINT,
    created_at DATETIME(3),
    updated_at DATETIME(3),
    deleted_at DATETIME(3)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_user_role (
    sys_user_id BIGINT UNSIGNED NOT NULL,
    sys_role_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (sys_user_id, sys_role_id),
    CONSTRAINT fk_sys_user_role_sys_user FOREIGN KEY (sys_user_id) REFERENCES sys_user (id),
    CONSTRAINT fk_sys_user_role_sys_role FOREIGN KEY (sys_role_id) REFERENCES sys_role (id)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_role_menu (
    sys_role_id BIGINT UNSIGNED NOT NULL,
    sys_menu_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (sys_role_id, sys_menu_id),
    CONSTRAINT fk_sys_role_menu_sys_role FOREIGN KEY (sys_role_id) REFERENCES sys_role (id),
    CONSTRAINT fk_sys_role_menu_sys_menu FOREIGN KEY (sys_menu_id) REFERENCES sys_menu (id)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS sys_menu_api (
    sys_menu_id BIGINT UNSIGNED NOT NULL,
    sys_api_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (sys_menu_id, sys_api_id),
    CONSTRAINT fk_sys_menu_api_sys_menu FOREIGN KEY (sys_menu_id) REFERENCES sys_menu (id),
    CONSTRAINT fk_sys_menu_api_sys_api FOREIGN KEY (sys_api_id) REFERENCES sys_api (id)
) ENGINE=InnoDB;

-- +statement
CREATE TABLE IF NOT EXISTS casbin_rule (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    ptype VARCHAR(100),
    v0 VARCHAR(100),
    v1 VARCHAR(100),
    v2 VARCHAR(100),
    v3 VARCHAR(100),
    v4 VARCHAR(100),
    v5 VARCHAR(100)
) ENGINE=InnoDB;

-- +statement
-- +if-missing column sys_user token_version
ALTER TABLE sys_user ADD COLUMN token_version BIGINT DEFAULT 0;

-- +statement
-- +if-missing column sys_operation_log resp_params
ALTER TABLE sys_operation_log ADD COLUMN resp_params TEXT;

-- +statement
-- +if-missing index sys_user idx_sys_user_created_at
CREATE INDEX idx_sys_user_created_at ON sys_user (created_at);

-- +statement
-- +if-missing index sys_user idx_sys_user_deleted_at
CREATE INDEX idx_sys_user_deleted_at ON sys_user (deleted_at);

-- +statement
-- +if-missing index sys_user idx_sys_user_username
CREATE UNIQUE INDEX idx_sys_user_username ON sys_user (username);

-- +statement
-- +if-missing index sys_role idx_sys_role_created_at
CREATE INDEX idx_sys_role_created_at ON sys_role (created_at);

-- +statement
-- +if-missing index sys_role idx_sys_role_deleted_at
CREATE INDEX idx_sys_role_deleted_at ON sys_role (deleted_at);

-- +statement
-- +if-missing index sys_role idx_sys_role_code
CREATE UNIQUE INDEX idx_sys_role_code ON sys_role (code);

-- +statement
-- +if-missing index sys_menu idx_sys_menu_created_at
CREATE INDEX idx_sys_menu_created_at ON sys_menu (created_at);

-- +statement
-- +if-missing index sys_menu idx_sys_menu_deleted_at
CREATE INDEX idx_sys_menu_deleted_at ON sys_menu (deleted_at);

-- +statement
-- +if-missing index sys_api idx_sys_api_created_at
CREATE INDEX idx_sys_api_created_at ON sys_api (created_at);

-- +statement
-- +if-missing index sys_api idx_sys_api_deleted_at
CREATE INDEX idx_sys_api_deleted_at ON sys_api (deleted_at);

-- +statement
-- +if-missing index sys_config idx_sys_config_created_at
CREATE INDEX idx_sys_config_created_at ON sys_config (created_at);

-- +statement
-- +if-missing index sys_config idx_sys_config_deleted_at
CREATE INDEX idx_sys_config_deleted_at ON sys_config (deleted_at);

-- +statement
-- +if-missing index sys_config idx_sys_config_group
CREATE INDEX idx_sys_config_group ON sys_config (`group`);

-- +statement
-- +if-missing index sys_config idx_sys_config_key
CREATE UNIQUE INDEX idx_sys_config_key ON sys_config (`key`);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_created_at
CREATE INDEX idx_sys_operation_log_created_at ON sys_operation_log (created_at);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_deleted_at
CREATE INDEX idx_sys_operation_log_deleted_at ON sys_operation_log (deleted_at);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_user_id
CREATE INDEX idx_sys_operation_log_user_id ON sys_operation_log (user_id);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_module
CREATE INDEX idx_sys_operation_log_module ON sys_operation_log (module);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_success
CREATE INDEX idx_sys_operation_log_success ON sys_operation_log (success);

-- +statement
-- +if-missing index sys_operation_log idx_sys_operation_log_client_ip
CREATE INDEX idx_sys_operation_log_client_ip ON sys_operation_log (client_ip);

-- +statement
-- +if-missing index casbin_rule idx_casbin_rule
CREATE UNIQUE INDEX idx_casbin_rule ON casbin_rule (ptype, v0, v1, v2, v3, v4, v5);
