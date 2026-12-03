-- +if-missing column sys_config dictionary_id
-- Keep options throughout the compatibility window. MySQL DDL may commit
-- before the ledger write, so each operation is safe to retry.
ALTER TABLE sys_config ADD COLUMN dictionary_id BIGINT UNSIGNED NULL;

-- +statement
-- +if-missing constraint sys_config fk_config_dictionary
ALTER TABLE sys_config ADD CONSTRAINT fk_config_dictionary
    FOREIGN KEY (dictionary_id) REFERENCES sys_dictionary (id) ON DELETE RESTRICT;
