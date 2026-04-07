package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	tele "gopkg.in/telebot.v3"

	"speech-app/internal/adapters/gigachat"
	"speech-app/internal/adapters/postgres"
	"speech-app/internal/adapters/salutespeech"
	"speech-app/internal/adapters/sber"
	tgadapter "speech-app/internal/adapters/telegram"
	"speech-app/internal/application"
	"speech-app/internal/config"
	"speech-app/internal/httpx"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.SberTLSInsecureSkipVerify {
		slog.Warn("outbound http client skips tls certificate verification")
	}

	store, err := postgres.Connect(context.Background(), cfg.PostgresDSN)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	httpClient, err := httpx.NewClient(120*time.Second, cfg.SberTLSBundlePath, cfg.SberTLSInsecureSkipVerify)
	if err != nil {
		log.Fatal(err)
	}
	oauthCl := &sber.OAuth{HTTP: httpClient}
	tokenCache := application.NewTokenCache(
		oauthCl,
		cfg.SaluteOAuthURL,
		cfg.SaluteAuthKey,
		cfg.SaluteScope,
		cfg.GigaOAuthURL,
		cfg.GigaAuthKey,
		cfg.GigaScope,
	)
	saluteCl := &salutespeech.Client{HTTP: httpClient, RESTBase: cfg.SaluteRESTBase}
	gigaCl := &gigachat.Client{HTTP: httpClient, APIBase: cfg.GigaAPIBase, Model: cfg.GigaModel}
	transcriber := &application.Transcriber{
		Salute:    saluteCl,
		PollEvery: cfg.RecognizePollEvery,
		MaxWait:   cfg.RecognizeMaxWait,
	}

	botPref := tele.Settings{
		Token:  cfg.TelegramBotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}
	bot, err := tele.NewBot(botPref)
	if err != nil {
		log.Fatal(err)
	}

	fileLoader := &tgadapter.FileLoader{Bot: bot}
	proc := &application.Processor{
		Users:       store,
		Meetings:    store,
		Files:       fileLoader,
		Tokens:      tokenCache,
		Transcriber: transcriber,
		LLM:         gigaCl,
	}

	jobs := make(chan application.Job, cfg.JobQueueSize)
	outcomes := make(chan application.Outcome, cfg.JobQueueSize)

	enqueue := func(j application.Job) bool {
		select {
		case jobs <- j:
			return true
		default:
			return false
		}
	}
	cmds := &application.Commands{
		Users:    store,
		Meetings: store,
		Enqueue:  enqueue,
	}
	h := &tgadapter.Handler{Commands: cmds, Jobs: jobs}

	for i := 0; i < cfg.WorkerCount; i++ {
		go func() {
			for j := range jobs {
				out := proc.Process(context.Background(), j)
				outcomes <- out
			}
		}()
	}
	go tgadapter.RunOutcomeSender(bot, outcomes)

	bot.Handle(tele.OnText, h.OnText)
	bot.Handle(tele.OnVoice, h.OnVoice)
	bot.Handle(tele.OnAudio, h.OnAudio)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		bot.Stop()
	}()

	bot.Start()
}
