CREATE DATABASE IF NOT EXISTS mahjong DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE mahjong;

CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    nickname VARCHAR(64) NOT NULL COLLATE utf8mb4_0900_as_cs,
    avatar VARCHAR(255) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    create_time BIGINT UNSIGNED NOT NULL,
    modify_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_users_nickname (nickname)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS player_resources (
    user_id BIGINT UNSIGNED NOT NULL,
    coins BIGINT NOT NULL DEFAULT 0,
    version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    create_time BIGINT UNSIGNED NOT NULL,
    modify_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (user_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS stints (
    id VARCHAR(64) NOT NULL,
    table_id VARCHAR(64) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    seat_index INT UNSIGNED NOT NULL,
    entry BIGINT NOT NULL DEFAULT 0,
    exit_resources BIGINT NOT NULL DEFAULT 0,
    start_time BIGINT UNSIGNED NOT NULL,
    end_time BIGINT UNSIGNED NOT NULL DEFAULT 0,
    version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    create_time BIGINT UNSIGNED NOT NULL,
    modify_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (id),
    KEY idx_stints_user_start (user_id, start_time),
    KEY idx_stints_user_end (user_id, end_time),
    KEY idx_stints_table_end (table_id, end_time)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS hand_settlements (
    hand_id VARCHAR(64) NOT NULL,
    table_id VARCHAR(64) NOT NULL,
    stint_id VARCHAR(64) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    seat_index INT UNSIGNED NOT NULL,
    delta_coins BIGINT NOT NULL,
    end_reason INT UNSIGNED NOT NULL DEFAULT 0,
    won INT UNSIGNED NOT NULL DEFAULT 0,
    fan_total INT UNSIGNED NOT NULL DEFAULT 0,
    multiplier BIGINT UNSIGNED NOT NULL DEFAULT 0,
    hua_zhu INT UNSIGNED NOT NULL DEFAULT 0,
    create_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (hand_id, user_id),
    KEY idx_hand_settlements_user_time (user_id, create_time),
    KEY idx_hand_settlements_table_time (table_id, create_time),
    KEY idx_hand_settlements_stint (stint_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS system_bots (
    bot_id INT UNSIGNED NOT NULL,
    name VARCHAR(64) NOT NULL,
    avatar VARCHAR(255) NOT NULL DEFAULT '',
    version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    create_time BIGINT UNSIGNED NOT NULL,
    modify_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (bot_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;
