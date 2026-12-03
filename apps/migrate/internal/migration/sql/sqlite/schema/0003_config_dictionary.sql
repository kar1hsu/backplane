-- +if-missing column sys_config dictionary_id
ALTER TABLE sys_config ADD COLUMN dictionary_id INTEGER NULL
    REFERENCES sys_dictionary (id) ON DELETE RESTRICT;

-- +statement
CREATE INDEX IF NOT EXISTS idx_sys_config_dictionary ON sys_config (dictionary_id);
