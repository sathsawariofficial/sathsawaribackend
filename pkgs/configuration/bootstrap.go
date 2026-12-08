package configuration

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"sync"
)

var once sync.Once
var ConfigurationData Configuration

// MigrateOnly is the -migrate-only flag: bring the database up to this build's schema
// and exit, without serving requests or starting the workers.
var MigrateOnly bool

func init() {
	once.Do(func() {
		configFile := flag.String("config", "", "Path to the configuration file")
		flag.BoolVar(&MigrateOnly, "migrate-only", false, "Migrate the database and exit without serving")
		flag.Parse()
		// Check if the configuration file is provided
		if *configFile == "" {
			log.Println("Usage: go run main.go -config /path/to/configuration.json")
			os.Exit(1)
		}

		err := LoadConfiguration(*configFile)
		if err != nil {
			log.Fatal("Error loading config file")
		}
	})
}

func LoadConfiguration(confFile string) error {
	log.Println("Trying to get configuration from ", confFile)

	// Read JSON file
	jsonData, err := os.ReadFile(confFile)
	if err != nil {
		log.Println("Failed to load conf file due to ", err.Error())
		return err
	}

	// Unmarshal JSON data into the struct
	err = json.Unmarshal(jsonData, &ConfigurationData)
	if err != nil {
		log.Println("Failed to unmarshal conf file due to ", err.Error())
		return err
	}

	if ConfigurationData.Timeout == 0 {
		ConfigurationData.Timeout = DEFAULT_TIMEOUT
	}

	applyAuthDefaults(&ConfigurationData.Auth)

	return nil
}

// applyAuthDefaults fills in any limit the configuration left out, so the limits are
// always on and a deployment only sets them to change them.
func applyAuthDefaults(auth *Auth) {
	if auth.OTP.MaxVerifyAttempts <= 0 {
		auth.OTP.MaxVerifyAttempts = DEFAULT_OTP_MAX_VERIFY_ATTEMPTS
	}
	if auth.OTP.MaxSendsPerWindow <= 0 {
		auth.OTP.MaxSendsPerWindow = DEFAULT_OTP_MAX_SENDS_PER_WINDOW
	}
	if auth.OTP.SendWindowSeconds <= 0 {
		auth.OTP.SendWindowSeconds = DEFAULT_OTP_SEND_WINDOW_SECONDS
	}
	if auth.Login.MaxFailedAttempts <= 0 {
		auth.Login.MaxFailedAttempts = DEFAULT_LOGIN_MAX_FAILED_ATTEMPTS
	}
	if auth.Login.LockoutSeconds <= 0 {
		auth.Login.LockoutSeconds = DEFAULT_LOGIN_LOCKOUT_SECONDS
	}
	if auth.RideCode.MaxFailedAttempts <= 0 {
		auth.RideCode.MaxFailedAttempts = DEFAULT_RIDE_CODE_MAX_FAILED_ATTEMPTS
	}
	if auth.RideCode.LockoutSeconds <= 0 {
		auth.RideCode.LockoutSeconds = DEFAULT_RIDE_CODE_LOCKOUT_SECONDS
	}
}
