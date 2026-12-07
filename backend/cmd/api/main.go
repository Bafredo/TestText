package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := loadConfig()
	logger := log.New(os.Stdout, "", log.LstdFlags|log.LUTC)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("parse db config: %v", err)
	}
	// Supabase pooler connections sit behind pgBouncer, so prepared statement
	// caching causes "prepared statement already exists" errors on reused sockets.
	dbCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	db, err := pgxpool.NewWithConfig(ctx, dbCfg)
	if err != nil {
		logger.Fatalf("connect db: %v", err)
	}
	defer db.Close()

	if err := runMigrations(ctx, db); err != nil {
		logger.Fatalf("migrations: %v", err)
	}

	app := &application{
		cfg: cfg,
		db:  db,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
		logger:   logger,
		limiters: newRateLimiters(),
	}

	mqttClient, err := connectMQTT(cfg, logger)
	if err != nil {
		logger.Fatalf("connect mqtt: %v", err)
	}
	defer mqttClient.Disconnect(250)
	app.mqttClient = mqttClient

	if err := app.subscribeMQTT(); err != nil {
		logger.Fatalf("subscribe mqtt: %v", err)
	}

	go app.dispatchLoop(ctx)
	go app.expireLoop(ctx)
	go app.deviceSweepLoop(ctx)

	server := &http.Server{
		Addr:              cfg.AppAddr,
		Handler:           app.routes(),
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	logger.Printf("api listening on %s", cfg.AppAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatalf("serve http: %v", err)
	}
}

func loadConfig() config {
	emailProvider := strings.ToLower(strings.TrimSpace(os.Getenv("EMAIL_PROVIDER")))
	if emailProvider == "" {
		if strings.TrimSpace(os.Getenv("SENDGRID_API_KEY")) != "" {
			emailProvider = "sendgrid"
		} else {
			emailProvider = "smtp"
		}
	}
	smtpFromName, smtpFromEmail := resolveEmailSender(os.Getenv("SMTP_FROM"), os.Getenv("SMTP_FROM_EMAIL"))

	return config{
		AppAddr:                 getEnv("APP_ADDR", ":8080"),
		AllowedOrigin:           getEnv("ALLOWED_ORIGIN", "*"),
		DatabaseURL:             mustEnv("DATABASE_URL"),
		JWTSecret:               getEnv("JWT_SECRET", "change-me"),
		SecretEncryptionKey:     getEnv("SECRET_ENCRYPTION_KEY", getEnv("JWT_SECRET", "change-me")),
		MQTTBrokerURL:           getEnv("MQTT_BROKER_URL", "tcp://localhost:1883"),
		MQTTClientID:            getEnv("MQTT_CLIENT_ID", fmt.Sprintf("devsms-api-%d", time.Now().Unix())),
		MQTTUsername:            os.Getenv("MQTT_USERNAME"),
		MQTTPassword:            os.Getenv("MQTT_PASSWORD"),
		MQTTDeviceJobTopic:      getEnv("MQTT_DEVICE_JOB_TOPIC", "sms/send/{deviceId}"),
		MQTTDeviceStatusTopic:   getEnv("MQTT_DEVICE_STATUS_TOPIC", "fampesa/notifications/sms/status"),
		MQTTAppSendTopic:        getEnv("MQTT_APP_SEND_TOPIC", "apps/+/sms/send"),
		MQTTAppEventTopicPrefix: getEnv("MQTT_APP_EVENT_TOPIC_PREFIX", "apps"),
		DispatchInterval:        mustDuration("DISPATCH_INTERVAL", 5*time.Second),
		DeviceStaleAfter:        mustDuration("DEVICE_STALE_AFTER", 45*time.Second),
		MPESABaseURL:            getEnv("MPESA_BASE_URL", "https://sandbox.safaricom.co.ke"),
		MPESAMockMode:           mustBool("MPESA_MOCK_MODE", true),
		MPESAConsumerKey:        os.Getenv("MPESA_CONSUMER_KEY"),
		MPESAConsumerSecret:     os.Getenv("MPESA_CONSUMER_SECRET"),
		MPESAShortcode:          os.Getenv("MPESA_SHORTCODE"),
		MPESAPasskey:            os.Getenv("MPESA_PASSKEY"),
		MPESACallbackURL:        getEnv("MPESA_CALLBACK_URL", "http://localhost:8080/v1/payments/mpesa/callback"),
		MPESATransactionType:    getEnv("MPESA_TRANSACTION_TYPE", "CustomerPayBillOnline"),
		PaystackBaseURL:         getEnv("PAYSTACK_BASE_URL", "https://api.paystack.co"),
		PaystackSecretKey:       os.Getenv("PAYSTACK_SECRET_KEY"),
		EmailProvider:           emailProvider,
		SendGridBaseURL:         getEnv("SENDGRID_BASE_URL", "https://api.sendgrid.com"),
		SendGridAPIKey:          os.Getenv("SENDGRID_API_KEY"),
		SMTPHost:                os.Getenv("SMTP_HOST"),
		SMTPPort:                mustInt("SMTP_PORT", 587),
		SMTPUsername:            os.Getenv("SMTP_USERNAME"),
		SMTPPassword:            os.Getenv("SMTP_PASSWORD"),
		SMTPFromName:            smtpFromName,
		SMTPFromEmail:           smtpFromEmail,
		SMTPFallbackToLog:       mustBool("SMTP_FALLBACK_TO_LOG", true),
		FrontendBaseURL:         getEnv("FRONTEND_BASE_URL", "http://localhost:5173"),
		RegistrationOTPValidity: mustDuration("REGISTRATION_OTP_VALIDITY", 10*time.Minute),
		PasswordResetValidity:   mustDuration("PASSWORD_RESET_VALIDITY", 30*time.Minute),
		AdminEmails:             parseEmailSet(getEnv("ADMIN_EMAILS", "randomwan10@gmail.com,admin@example.com")),
	}
}

func connectMQTT(cfg config, logger *log.Logger) (mqtt.Client, error) {
	opts := mqtt.NewClientOptions().
		AddBroker(cfg.MQTTBrokerURL).
		SetClientID(cfg.MQTTClientID).
		SetAutoReconnect(true).
		SetCleanSession(false)
	if cfg.MQTTUsername != "" {
		opts.SetUsername(cfg.MQTTUsername)
		opts.SetPassword(cfg.MQTTPassword)
	}
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		logger.Printf("mqtt connection lost: %v", err)
	})
	opts.SetOnConnectHandler(func(_ mqtt.Client) {
		logger.Printf("mqtt connected to %s", cfg.MQTTBrokerURL)
	})

	client := mqtt.NewClient(opts)
	token := client.Connect()
	if ok := token.WaitTimeout(15 * time.Second); !ok {
		return nil, errors.New("mqtt connect timeout")
	}
	if err := token.Error(); err != nil {
		return nil, err
	}
	return client, nil
}

func runMigrations(ctx context.Context, db *pgxpool.Pool) error {
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		contents, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, string(contents)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}
