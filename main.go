package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	server "mahjong/mod/server"
)

func main() {
	addr := flag.String("addr", ":8080", "http listen address")
	dataDir := flag.String("data-dir", "data", "directory holding config.json")
	mysqlDSN := flag.String("mysql-dsn", os.Getenv("MAHJONG_MYSQL_DSN"), "MySQL DSN (or MAHJONG_MYSQL_DSN)")
	inviteCode := flag.String("invite-code", os.Getenv("MAHJONG_INVITE_CODE"), "registration invite code")
	trustProxy := flag.Bool("trust-proxy", false, "trust X-Forwarded-For / X-Real-IP from a reverse proxy")
	maxTables := flag.Int("max-tables", 100, "maximum number of concurrent tables")
	flag.Parse()

	if *mysqlDSN == "" {
		log.Fatal("MySQL DSN is required: set -mysql-dsn or MAHJONG_MYSQL_DSN")
	}

	module, err := server.NewModule(server.Options{
		Addr:       *addr,
		DataDir:    *dataDir,
		MySQLDSN:   *mysqlDSN,
		InviteCode: *inviteCode,
		TrustProxy: *trustProxy,
		MaxTables:  *maxTables,
	})
	if err != nil {
		log.Fatalf("create module failed, err=%v", err)
	}
	if err := module.Init(); err != nil {
		log.Fatalf("init module failed, err=%v", err)
	}
	defer func() {
		if err := module.Destroy(); err != nil {
			log.Printf("destroy module failed, err=%v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Printf("mahjong server listening on %s", *addr)
	if err := module.Run(ctx); err != nil {
		log.Fatalf("run module failed, err=%v", err)
	}
}
