package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TelegramBotToken          string
	PostgresDSN               string
	SberTLSBundlePath         string
	SberTLSInsecureSkipVerify bool
	SaluteOAuthURL            string
	SaluteRESTBase            string
	SaluteAuthKey             string
	SaluteScope               string
	GigaOAuthURL              string
	GigaAPIBase               string
	GigaAuthKey               string
	GigaScope                 string
	GigaModel                 string
	WorkerCount               int
	JobQueueSize              int
	RecognizePollEvery        time.Duration
	RecognizeMaxWait          time.Duration
}

func Load() (Config, error) {
	if err := mergeDotEnv(); err != nil {
		return Config{}, err
	}
	sec := getenvInt("RECOGNIZE_POLL_EVERY_SEC", 3)
	if sec < 1 {
		sec = 3
	}
	min := getenvInt("RECOGNIZE_MAX_WAIT_MIN", 15)
	if min < 1 {
		min = 15
	}
	wc := getenvInt("WORKER_COUNT", 4)
	if wc < 1 {
		wc = 1
	}
	js := getenvInt("JOB_QUEUE_SIZE", 64)
	if js < 1 {
		js = 1
	}
	c := Config{
		TelegramBotToken:          strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")),
		PostgresDSN:               strings.TrimSpace(os.Getenv("POSTGRES_DSN")),
		SberTLSBundlePath:         strings.TrimSpace(os.Getenv("SBER_TLS_CA_BUNDLE")),
		SberTLSInsecureSkipVerify: envBool("SBER_TLS_INSECURE_SKIP_VERIFY"),
		SaluteOAuthURL:            getenv("SALUTE_SPEECH_OAUTH_URL", "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"),
		SaluteRESTBase:            getenv("SALUTE_SPEECH_REST_BASE", "https://smartspeech.sber.ru/rest/v1"),
		SaluteAuthKey:             strings.TrimSpace(os.Getenv("SALUTE_SPEECH_AUTH_KEY")),
		SaluteScope:               getenv("SALUTE_SPEECH_SCOPE", "SALUTE_SPEECH_PERS"),
		GigaOAuthURL:              getenv("GIGACHAT_OAUTH_URL", "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"),
		GigaAPIBase:               getenv("GIGACHAT_API_BASE", "https://gigachat.devices.sberbank.ru/api/v1"),
		GigaAuthKey:               strings.TrimSpace(os.Getenv("GIGACHAT_AUTH_KEY")),
		GigaScope:                 getenv("GIGACHAT_SCOPE", "GIGACHAT_API_PERS"),
		GigaModel:                 getenv("GIGACHAT_MODEL", "GigaChat"),
		WorkerCount:               wc,
		JobQueueSize:              js,
		RecognizePollEvery:        time.Duration(sec) * time.Second,
		RecognizeMaxWait:          time.Duration(min) * time.Minute,
	}
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func LoadPostgresDSN() (string, error) {
	if err := mergeDotEnv(); err != nil {
		return "", err
	}
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_DSN"))
	if dsn == "" {
		return "", fmt.Errorf("POSTGRES_DSN is required")
	}
	return dsn, nil
}

func (c Config) validate() error {
	if c.TelegramBotToken == "" {
		return fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}
	if c.PostgresDSN == "" {
		return fmt.Errorf("POSTGRES_DSN is required")
	}
	if c.SaluteAuthKey == "" {
		return fmt.Errorf("SALUTE_SPEECH_AUTH_KEY is required")
	}
	return nil
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func envBool(key string) bool {
	s := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch s {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func mergeDotEnv() error {
	p := dotEnvPath()
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) && strings.TrimSpace(os.Getenv("DOTENV_PATH")) == "" {
			return nil
		}
		return fmt.Errorf("read %s: %w", p, err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return nil
}

func dotEnvPath() string {
	if p := strings.TrimSpace(os.Getenv("DOTENV_PATH")); p != "" {
		return p
	}
	if gomod := strings.TrimSpace(os.Getenv("GOMOD")); gomod != "" && gomod != "/dev/null" {
		p := filepath.Join(filepath.Dir(gomod), ".env")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	p := filepath.Join(wd, ".env")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}

	return ""
}
