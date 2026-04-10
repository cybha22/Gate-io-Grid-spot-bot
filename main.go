package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"flows/config"
	"flows/controller"
	"flows/view"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("file .env tidak ditemukan, menggunakan environment variable: %v", err)
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("gagal load konfigurasi: %v", err)
	}

	view.LogSetup(cfg)

	bot, err := controller.NewGridBot(cfg)
	if err != nil {
		log.Fatalf("gagal inisialisasi bot: %v", err)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("signal shutdown diterima...")
		bot.Shutdown()
		os.Exit(0)
	}()

	if err := bot.Run(); err != nil {
		log.Fatalf("bot error: %v", err)
	}
}
