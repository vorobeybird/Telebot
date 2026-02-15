package main

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"telebot_project/container"

	"github.com/joho/godotenv"
	"gopkg.in/telebot.v3"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Fatal("Error loading .env file")
	}

	pref := telebot.Settings{
		Token:  os.Getenv("BOT_TOKEN"),
		Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := telebot.NewBot(pref)
	if err != nil {
		log.Fatal(err)
		return
	}

	mgr, err := container.NewManager()
	if err != nil {
		log.Fatal("Failed to initialize Docker client: ", err)
	}

	// Authorized users
	authorizedUsers := map[int64]bool{
		250167859: true,
		123456789: true,
	}

	b.Handle("/start", func(c telebot.Context) error {
		return c.Reply("Welcome")
	})

	b.Handle("/help", func(c telebot.Context) error {
		return c.Reply("Send me a sticker")
	})

	b.Handle("hi", func(c telebot.Context) error {
		return c.Reply("Hey there")
	})

	// Catch-all handler for text to mimic bot.on(message)
	// In Telegraf, this runs if no previous handler matched and stopped propagation.
	// We'll also attach this to stickers since the help message implies sticker usage.
	catchAll := func(c telebot.Context) error {
		log.Printf("Received message")

		if !authorizedUsers[c.Sender().ID] {
			return c.Reply("Unauthorized access. You are not allowed to use this bot.")
		}

		text := strings.ToLower(c.Text())
		if strings.Contains(text, "run jupyter") {
			c.Reply("Starting Jupyter Notebook...")
			msg, err := mgr.StartJupyter(context.Background())
			if err != nil {
				log.Printf("Error starting Jupyter: %v", err)
				return c.Reply("Error starting Jupyter: " + err.Error())
			}
			return c.Reply(msg)
		}

		if strings.Contains(text, "stop jupyter") {
			c.Reply("Stopping Jupyter Notebook...")
			msg, err := mgr.StopJupyter(context.Background())
			if err != nil {
				log.Printf("Error stopping Jupyter: %v", err)
				return c.Reply("Error stopping Jupyter: " + err.Error())
			}
			return c.Reply(msg)
		}

		return nil
	}

	b.Handle(telebot.OnText, catchAll)
	b.Handle(telebot.OnSticker, catchAll)
	// Add other media types if strictly necessary, but sticking to observed scope for now.

	log.Println("Bot started...")
	b.Start()
}
