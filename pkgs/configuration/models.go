package configuration

import (
	"go.uber.org/zap/zapcore"
)

type Configuration struct {
	RestPort      string         `json:"rest_port"`
	SocketPort    string         `json:"socket_port"`
	Envirnment    string         `json:"envirnment"`
	PageSize      int            `json:"page_size"`
	Timeout       int            `json:"timeout"`
	Database      DatabaseConfig `json:"database"`
	Tracing       Tracing        `json:"tracing"`
	Auth          Auth           `json:"auth"`
	Alert         AlertConfig    `json:"alertConfig"`
	Integerations Integerations  `json:"integerations"`
	General       General        `json:"general"`
}

type Integerations struct {
	SMS     SMS     `json:"sms"`
	Telenor Telenor `json:"telenor"`
}

// Telenor Corporate Call & SMS, leave msisdn empty to disable
type Telenor struct {
	URL      string `json:"url"`
	MSISDN   string `json:"msisdn"`
	Password string `json:"password"`
	Mask     string `json:"mask"`
}

type SMS struct {
	LocalSMSService bool   `json:"local_sms_service"`
	URL             string `json:"url"`
	APIKey          string `json:"apiKey"`
	Mask            string `json:"mask"`
}

type General struct {
	DocsPath string `json:"docs_path"`
	// WebsitePath is the folder of the built website, website/dist/ when empty
	WebsitePath string `json:"website_path"`
	// MediaPath is the folder uploaded pictures are kept in, ./media when empty. It has
	// to be a volume that outlives the process.
	MediaPath string `json:"media_path"`
	// PrivatePath is the folder documents nobody but the console may see are kept in,
	// ./private when empty. It is never served, and has to outlive the process too.
	PrivatePath string `json:"private_path"`
	// MediaURL is the public address pictures are linked under, such as an ngrok
	// address while testing, with the production site used when empty.
	MediaURL string  `json:"media_url"`
	Tickers  Tickers `json:"tickers"`
}

type Tickers struct {
	RideCloseScheduler int `json:"ride_close_scheduler"`
	BroadcastScheduler int `json:"broadcast_scheduler"`
}

type Auth struct {
	Secrect        string `json:"secret"`
	ExpirationTime int    `json:"expTime"`
	IV16           string `json:"iv16"`

	// EncryptionKey is the master secret the user id inside a token is encrypted
	// with. Left empty, iv16 is used so an existing configuration keeps working, but
	// a dedicated long random value is what a deployment should set.
	EncryptionKey string `json:"encryptionKey"`

	// ReturnOTPInResponse puts the one time code in the API response so a developer
	// without an sms gateway can finish a flow. It only takes effect when the
	// environment is not production.
	ReturnOTPInResponse bool `json:"returnOtpInResponse"`

	OTP      OTPLimits      `json:"otp"`
	Login    LoginLimits    `json:"login"`
	RideCode RideCodeLimits `json:"rideCode"`
}

// OTPLimits bounds how often a one time code can be asked for and how often it can
// be guessed. A zero value falls back to the default in constants.go.
type OTPLimits struct {
	MaxVerifyAttempts int `json:"maxVerifyAttempts"`
	MaxSendsPerWindow int `json:"maxSendsPerWindow"`
	SendWindowSeconds int `json:"sendWindowSeconds"`
}

// RideCodeLimits bounds how many wrong booking codes a ride takes in a window before
// booking it with a code is paused until the window ends. The code is six digits, so
// without this it could be found by trying them all.
type RideCodeLimits struct {
	MaxFailedAttempts int `json:"maxFailedAttempts"`
	LockoutSeconds    int `json:"lockoutSeconds"`
}

// LoginLimits locks a number out for a while after too many wrong passwords.
type LoginLimits struct {
	MaxFailedAttempts int `json:"maxFailedAttempts"`
	LockoutSeconds    int `json:"lockoutSeconds"`
}

type Tracing struct {
	Level             []string              `json:"level"`
	FileModeEnable    bool                  `json:"fileModeEnable"`
	ConsoleModeEnable bool                  `json:"consoleModeEnable"`
	Rotationtime      int                   `json:"rotationtime"`
	Path              string                `json:"path"`
	Name              string                `json:"name"`
	MaxSize           int                   `json:"maxSize"`
	EncoderConfig     zapcore.EncoderConfig `json:"encoderConfig"`
}

type DatabaseConfig struct {
	Postgres PostgresConfig `json:"postgres"`
	Redis    RedisConfig    `json:"redis"`
}

type PostgresConfig struct {
	Host     string `json:"host"`
	User     string `json:"user"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Port     string `json:"port"`
}

type RedisConfig struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	Password string `json:"password"`
	Database int    `json:"database"`
	TTL      int    `json:"ttl"`
}

type AlertConfig struct {
	DiscordWebhookURL string `json:"discord_webhook_url"`
	ResourceLogPath   string `json:"resource_log_path"`
	APIStatsPath      string `json:"api_stats_path"`

	MaxCPUPercent float64 `json:"max_cpu_percent"`
	MaxMemPercent float64 `json:"max_mem_percent"`
	MaxFDPercent  float64 `json:"max_fd_percent"`

	CheckInterval    int `json:"check_interval"`
	LogWriteInterval int `json:"log_write_interval"`
}
