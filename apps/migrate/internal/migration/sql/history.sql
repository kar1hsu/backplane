-- MySQL executes the engine clause so data changes and their history are transactional.
CREATE TABLE IF NOT EXISTS backplane_schema_migrations (
    stage VARCHAR(16) NOT NULL,
    version INTEGER NOT NULL,
    name VARCHAR(160) NOT NULL,
    checksum CHAR(64) NOT NULL,
    applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (stage, version)
) /*! ENGINE=InnoDB */;
