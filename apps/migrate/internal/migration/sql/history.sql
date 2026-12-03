-- Keep the migration history in InnoDB on MySQL.
CREATE TABLE IF NOT EXISTS backplane_schema_migrations (
    version INTEGER PRIMARY KEY,
    name VARCHAR(160) NOT NULL,
    checksum CHAR(64) NOT NULL,
    applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) /*! ENGINE=InnoDB */;
