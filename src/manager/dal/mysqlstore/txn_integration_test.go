package mysqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"mahjong/src/domain/entity"
	dal "mahjong/src/manager/dal"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/repo/stint"
	"mahjong/src/manager/dal/repo/user"
	"mahjong/src/manager/dal/txn"
)

const integrationSchema = `
CREATE TABLE IF NOT EXISTS stints (
    id VARCHAR(64) NOT NULL PRIMARY KEY,
    table_id VARCHAR(64) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    seat_index INT UNSIGNED NOT NULL,
    entry BIGINT NOT NULL DEFAULT 0,
    exit_resources BIGINT NOT NULL DEFAULT 0,
    start_time BIGINT UNSIGNED NOT NULL DEFAULT 0,
    end_time BIGINT UNSIGNED NOT NULL DEFAULT 0,
    version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    create_time BIGINT UNSIGNED NOT NULL DEFAULT 0,
    modify_time BIGINT UNSIGNED NOT NULL DEFAULT 0
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    nickname VARCHAR(64) NOT NULL,
    avatar VARCHAR(255) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    version BIGINT UNSIGNED NOT NULL DEFAULT 1,
    create_time BIGINT UNSIGNED NOT NULL,
    modify_time BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_users_nickname (nickname)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

CREATE TABLE IF NOT EXISTS player_resources (
    user_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    coins BIGINT NOT NULL DEFAULT 0,
    version BIGINT UNSIGNED NOT NULL DEFAULT 0,
    create_time BIGINT UNSIGNED NOT NULL DEFAULT 0,
    modify_time BIGINT UNSIGNED NOT NULL DEFAULT 0
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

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
    PRIMARY KEY (hand_id, user_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;
`

func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MAHJONG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MAHJONG_TEST_MYSQL_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open test mysql: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		t.Fatalf("ping test mysql: %v", err)
	}
	for _, statement := range splitStatements(integrationSchema) {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			t.Fatalf("create test schema: %v", err)
		}
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMaxNumericTableIdIntegration(t *testing.T) {
	db := openIntegrationDB(t)
	repo := stint.NewSQLRepo(db)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	previous, err := repo.MaxNumericTableId(ctx)
	if err != nil {
		t.Fatalf("read initial maximum: %v", err)
	}
	prefix := fmt.Sprintf("it-table-number-%d-", time.Now().UnixNano())
	t.Cleanup(func() { db.ExecContext(context.Background(), "DELETE FROM stints WHERE id LIKE ?", prefix+"%") })
	for i, tableId := range []string{
		strconv.FormatUint(previous+7, 10),
		strconv.FormatUint(previous+12, 10),
		"table-999999999999",
		"999999999999suffix",
		"-999999999999",
	} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO stints (id, table_id, user_id, seat_index, start_time, end_time, create_time, modify_time) VALUES (?, ?, 100, 0, 1, 2, 1, 1)",
			prefix+strconv.Itoa(i), tableId); err != nil {
			t.Fatalf("insert historical stint: %v", err)
		}
	}
	if highest, err := repo.MaxNumericTableId(ctx); err != nil || highest != previous+12 {
		t.Fatalf("highest numeric table id = %d with error %v, want %d", highest, err, previous+12)
	}
}

func TestTxnSettleHandIntegration(t *testing.T) {
	db := openIntegrationDB(t)
	svc := newTxnService(db)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	winner := int64(700000000000 + stamp%1_000_000_000)
	loser := winner + 1
	tableId := fmt.Sprintf("it-table-%d", stamp)
	handId := fmt.Sprintf("it-hand-%d", stamp)
	botHandId := handId + "-bot"
	now := time.Now().Unix()
	winnerStint := fmt.Sprintf("it-stint-%d-0", stamp)
	loserStint := fmt.Sprintf("it-stint-%d-1", stamp)
	botStint := fmt.Sprintf("it-stint-%d-bot", stamp)
	botUser := int64(1_000_000_000_001)

	t.Cleanup(func() {
		db.ExecContext(context.Background(), "DELETE FROM hand_settlements WHERE hand_id IN (?, ?)", handId, botHandId)
		db.ExecContext(context.Background(), "DELETE FROM stints WHERE id IN (?, ?, ?)", winnerStint, loserStint, botStint)
		db.ExecContext(context.Background(), "DELETE FROM player_resources WHERE user_id IN (?, ?, ?)", winner, loser, botUser)
	})

	for seat, item := range []struct {
		userId int64
		stint  string
	}{{winner, winnerStint}, {loser, loserStint}} {
		if err := svc.CreateStint(ctx, txn.StintCreateParam{Stint: &entity.Stint{
			Id:        item.stint,
			TableId:   tableId,
			UserId:    item.userId,
			SeatIndex: seat,
			StartTime: now,
			Base:      entity.Base{CreateTime: now, ModifyTime: now},
		}}); err != nil {
			t.Fatalf("create stint seat %d: %v", seat, err)
		}
	}

	param := txn.HandSettleParam{
		HandId:  handId,
		TableId: tableId,
		Now:     now,
		Entries: []txn.HandSettleEntry{
			{StintId: winnerStint, UserId: winner, SeatIndex: 0, DeltaCoins: 30, Won: true, FanTotal: 2, Multiplier: 3},
			{StintId: loserStint, UserId: loser, SeatIndex: 1, DeltaCoins: -30},
		},
	}
	balances, err := svc.SettleHand(ctx, param)
	if err != nil {
		t.Fatalf("settle hand: %v", err)
	}
	if balances[winner] != 30 || balances[loser] != -30 {
		t.Fatalf("unexpected balances %+v", balances)
	}
	if exit := stintExit(t, db, winnerStint); exit != 30 {
		t.Fatalf("winner stint exit = %d, want 30", exit)
	}
	if exit := stintExit(t, db, loserStint); exit != -30 {
		t.Fatalf("loser stint exit = %d, want -30", exit)
	}

	balances, err = svc.SettleHand(ctx, param)
	if err != nil {
		t.Fatalf("settle hand replay: %v", err)
	}
	if balances[winner] != 30 || balances[loser] != -30 {
		t.Fatalf("replay must be idempotent, got %+v", balances)
	}
	if count := settlementCount(t, db, handId); count != 2 {
		t.Fatalf("expected 2 settlement rows, got %d", count)
	}

	if err := svc.CreateStint(ctx, txn.StintCreateParam{Stint: &entity.Stint{
		Id:        botStint,
		TableId:   tableId,
		UserId:    botUser,
		SeatIndex: 2,
		StartTime: now,
		Base:      entity.Base{CreateTime: now, ModifyTime: now},
	}}); err != nil {
		t.Fatalf("create bot stint: %v", err)
	}
	bot := txn.HandSettleParam{
		HandId:  botHandId,
		TableId: tableId,
		Now:     now,
		Entries: []txn.HandSettleEntry{{StintId: botStint, UserId: botUser, SeatIndex: 2, DeltaCoins: 5}},
	}
	botBalances, err := svc.SettleHand(ctx, bot)
	if err != nil {
		t.Fatalf("bot settlement: %v", err)
	}
	if botBalances[botUser] != 5 {
		t.Fatalf("bot balance = %d, want 5", botBalances[botUser])
	}
	if exit := stintExit(t, db, botStint); exit != 5 {
		t.Fatalf("bot stint exit = %d, want 5", exit)
	}

	if err := svc.CloseStint(ctx, txn.StintCloseParam{StintId: winnerStint, Now: now + 1}); err != nil {
		t.Fatalf("close stint: %v", err)
	}
	if end := stintEnd(t, db, winnerStint); end != now+1 {
		t.Fatalf("stint end_time = %d, want %d", end, now+1)
	}
	if err := svc.CloseStint(ctx, txn.StintCloseParam{StintId: winnerStint, Now: now + 2}); err != nil {
		t.Fatalf("close stint twice: %v", err)
	}
	if end := stintEnd(t, db, winnerStint); end != now+1 {
		t.Fatalf("second close must not change end_time, got %d", end)
	}
}

func stintExit(t *testing.T, db *sql.DB, stintId string) int64 {
	t.Helper()
	var exit int64
	if err := db.QueryRow("SELECT exit_resources FROM stints WHERE id = ?", stintId).Scan(&exit); err != nil {
		t.Fatalf("read stint exit: %v", err)
	}
	return exit
}

func stintEnd(t *testing.T, db *sql.DB, stintId string) int64 {
	t.Helper()
	var end int64
	if err := db.QueryRow("SELECT end_time FROM stints WHERE id = ?", stintId).Scan(&end); err != nil {
		t.Fatalf("read stint end: %v", err)
	}
	return end
}

func TestStoreLeaderboardIntegration(t *testing.T) {
	db := openIntegrationDB(t)
	store := &Store{db: db, users: user.NewSQLRepo(db), profiles: botprofile.New()}
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	botUser := botprofile.BotUserId(botprofile.BotIDBenben)
	now := time.Now().Unix()
	tableId := fmt.Sprintf("it-leaderboard-table-%d", stamp)
	handId := fmt.Sprintf("it-leaderboard-hand-%d", stamp)
	stintId := fmt.Sprintf("it-leaderboard-stint-%d", stamp)
	const score = int64(4_000_000_000)

	if _, err := db.ExecContext(ctx, "DELETE FROM player_resources WHERE user_id = ?", botUser); err != nil {
		t.Fatalf("reset bot resources: %v", err)
	}
	t.Cleanup(func() {
		db.ExecContext(context.Background(), "DELETE FROM hand_settlements WHERE hand_id = ?", handId)
		db.ExecContext(context.Background(), "DELETE FROM stints WHERE id = ?", stintId)
		db.ExecContext(context.Background(), "DELETE FROM player_resources WHERE user_id = ?", botUser)
	})
	svc := newTxnService(db)
	if err := svc.CreateStint(ctx, txn.StintCreateParam{Stint: &entity.Stint{
		Id: stintId, TableId: tableId, UserId: botUser, SeatIndex: 3, StartTime: now,
		Base: entity.Base{CreateTime: now, ModifyTime: now},
	}}); err != nil {
		t.Fatalf("create bot stint: %v", err)
	}
	if _, err := svc.SettleHand(ctx, txn.HandSettleParam{
		HandId: handId, TableId: tableId, Now: now,
		Entries: []txn.HandSettleEntry{{StintId: stintId, UserId: botUser, SeatIndex: 3, DeltaCoins: score}},
	}); err != nil {
		t.Fatalf("settle bot hand: %v", err)
	}

	entries, err := store.Top(ctx, 100)
	if err != nil {
		t.Fatalf("read leaderboard: %v", err)
	}
	var found *dal.LeaderboardEntry
	for index, entry := range entries {
		if entry.Rank != index+1 {
			t.Fatalf("entry %d rank = %d", index, entry.Rank)
		}
		if index > 0 && entries[index-1].Score < entry.Score {
			t.Fatalf("leaderboard is not sorted: %+v", entries)
		}
		if entry.Score <= 0 {
			t.Fatalf("leaderboard includes a non-positive score: %+v", entry)
		}
		if entry.UserId == botUser {
			found = entry
		}
	}
	if found == nil || !found.IsBot || found.Score != score || found.Nickname != "犇犇" || found.Avatar != "cow-handshake" {
		t.Fatalf("bot leaderboard entry = %+v", found)
	}
}

func settlementCount(t *testing.T, db *sql.DB, handId string) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM hand_settlements WHERE hand_id = ?", handId).Scan(&count); err != nil {
		t.Fatalf("count settlements: %v", err)
	}
	return count
}

func splitStatements(script string) []string {
	var statements []string
	start := 0
	for index := 0; index < len(script); index++ {
		if script[index] != ';' {
			continue
		}
		statement := script[start:index]
		if len(statement) > 0 {
			statements = append(statements, statement)
		}
		start = index + 1
	}
	return statements
}
