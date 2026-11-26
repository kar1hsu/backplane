-- +if-missing column sys_config enabled
ALTER TABLE sys_config ADD COLUMN enabled BOOLEAN NOT NULL DEFAULT TRUE;

-- +statement
-- +if-missing column sys_config revision
ALTER TABLE sys_config ADD COLUMN revision BIGINT NOT NULL DEFAULT 1;

-- +statement
CREATE TABLE IF NOT EXISTS sys_dictionary (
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
CREATE TABLE IF NOT EXISTS sys_dictionary_item (
    dictionary_id INTEGER NOT NULL,
    value TEXT COLLATE BINARY NOT NULL,
    label VARCHAR(64) NOT NULL,
    sort INTEGER NOT NULL,
    enabled BOOLEAN NOT NULL,
    PRIMARY KEY (dictionary_id, value),
    CONSTRAINT fk_sys_dictionary_items FOREIGN KEY (dictionary_id) REFERENCES sys_dictionary (id) ON DELETE CASCADE
);

-- +statement
CREATE UNIQUE INDEX IF NOT EXISTS idx_sys_dictionary_code ON sys_dictionary (code);
