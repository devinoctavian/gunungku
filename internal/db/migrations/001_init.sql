CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    email VARCHAR(190) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(120) NOT NULL,
    phone VARCHAR(32) NOT NULL DEFAULT '',
    role VARCHAR(16) NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS trails (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    slug VARCHAR(64) NOT NULL,
    name VARCHAR(120) NOT NULL,
    elevation_m INT NOT NULL,
    daily_tariff_idr INT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    weather_condition VARCHAR(16) NOT NULL DEFAULT 'CERAH',
    weather_note VARCHAR(255) NOT NULL DEFAULT '',
    description TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_trails_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS checkpoints (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    trail_id BIGINT UNSIGNED NOT NULL,
    name VARCHAR(120) NOT NULL,
    sequence_order INT NOT NULL,
    elevation_m INT NOT NULL,
    is_basecamp TINYINT(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    UNIQUE KEY uq_checkpoints_trail_seq (trail_id, sequence_order),
    CONSTRAINT fk_checkpoints_trail FOREIGN KEY (trail_id) REFERENCES trails (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS daily_quotas (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    trail_id BIGINT UNSIGNED NOT NULL,
    quota_date DATE NOT NULL,
    max_quota INT NOT NULL,
    remaining_quota INT NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_daily_quotas_trail_date (trail_id, quota_date),
    KEY idx_daily_quotas_date (quota_date),
    CONSTRAINT fk_daily_quotas_trail FOREIGN KEY (trail_id) REFERENCES trails (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS bookings (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    booking_code VARCHAR(32) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    trail_id BIGINT UNSIGNED NOT NULL,
    exit_trail_id BIGINT UNSIGNED NULL,
    climb_date DATE NOT NULL,
    exit_date DATE NOT NULL,
    member_count INT NOT NULL,
    retribution_total_idr INT NOT NULL,
    retribution_status VARCHAR(16) NOT NULL DEFAULT 'UNPAID',
    status VARCHAR(16) NOT NULL DEFAULT 'CONFIRMED',
    emergency_contact_name VARCHAR(120) NOT NULL,
    emergency_contact_phone VARCHAR(32) NOT NULL,
    expected_return_at DATETIME NOT NULL,
    checked_in_at DATETIME NULL,
    checked_out_at DATETIME NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_bookings_code (booking_code),
    KEY idx_bookings_status_return (status, expected_return_at),
    KEY idx_bookings_user (user_id, created_at),
    KEY idx_bookings_trail_date (trail_id, climb_date),
    CONSTRAINT fk_bookings_user FOREIGN KEY (user_id) REFERENCES users (id),
    CONSTRAINT fk_bookings_trail FOREIGN KEY (trail_id) REFERENCES trails (id),
    CONSTRAINT fk_bookings_exit_trail FOREIGN KEY (exit_trail_id) REFERENCES trails (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS booking_members (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    booking_id BIGINT UNSIGNED NOT NULL,
    full_name VARCHAR(120) NOT NULL,
    identity_number VARCHAR(64) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    is_leader TINYINT(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    UNIQUE KEY uq_booking_members_identity (booking_id, identity_number),
    CONSTRAINT fk_booking_members_booking FOREIGN KEY (booking_id) REFERENCES bookings (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS checkpoint_logs (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    booking_id BIGINT UNSIGNED NOT NULL,
    checkpoint_id BIGINT UNSIGNED NOT NULL,
    recorded_by BIGINT UNSIGNED NOT NULL,
    note VARCHAR(255) NOT NULL DEFAULT '',
    recorded_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_checkpoint_logs_booking_time (booking_id, recorded_at),
    CONSTRAINT fk_checkpoint_logs_booking FOREIGN KEY (booking_id) REFERENCES bookings (id) ON DELETE CASCADE,
    CONSTRAINT fk_checkpoint_logs_checkpoint FOREIGN KEY (checkpoint_id) REFERENCES checkpoints (id),
    CONSTRAINT fk_checkpoint_logs_user FOREIGN KEY (recorded_by) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
