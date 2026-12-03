ALTER TABLE sys_config ADD COLUMN IF NOT EXISTS dictionary_id BIGINT NULL;

-- +statement
-- +if-missing constraint sys_config fk_config_dictionary
ALTER TABLE sys_config ADD CONSTRAINT fk_config_dictionary
    FOREIGN KEY (dictionary_id) REFERENCES sys_dictionary (id) ON DELETE RESTRICT;

-- +statement
CREATE INDEX IF NOT EXISTS idx_sys_config_dictionary ON sys_config (dictionary_id);
