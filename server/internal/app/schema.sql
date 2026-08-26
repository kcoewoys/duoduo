CREATE TABLE IF NOT EXISTS devices (
  id VARCHAR(32) PRIMARY KEY,
  published_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
  claimed_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE IF NOT EXISTS contents (
  id CHAR(10) PRIMARY KEY,
  owner_device_id VARCHAR(32) NOT NULL,
  body VARCHAR(400) NOT NULL,
  body_hash BINARY(32) NOT NULL,
  status ENUM('active', 'claimed', 'expired') NOT NULL DEFAULT 'active',
  claimed_by VARCHAR(32) NULL,
  claimed_at DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  INDEX idx_queue (status, expires_at, created_at, id),
  INDEX idx_owner_active (owner_device_id, status, expires_at),
  CONSTRAINT fk_content_owner FOREIGN KEY (owner_device_id) REFERENCES devices(id),
  CONSTRAINT fk_content_claimant FOREIGN KEY (claimed_by) REFERENCES devices(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
