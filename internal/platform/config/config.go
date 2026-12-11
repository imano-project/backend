package config

import "os"

// Config contains infrastructure settings; credentials use the AWS SDK default chain.
type Config struct {
	HTTPAddress             string
	DynamoDBEndpoint        string
	S3Endpoint              string
	HistoryTable            string
	AnalysisTable           string
	AppTable                string
	UsersTable              string
	UserGoogleAccountsTable string
	PlacesTable             string
	UserRulesTable          string
	Bucket                  string
}

func Load() Config {
	return Config{
		HTTPAddress:             value("HTTP_ADDR", ":8080"),
		DynamoDBEndpoint:        os.Getenv("DYNAMODB_ENDPOINT"),
		S3Endpoint:              os.Getenv("S3_ENDPOINT"),
		HistoryTable:            value("HISTORY_TABLE", "imano-history"),
		AnalysisTable:           value("ANALYSIS_TABLE", "imano-analysis"),
		AppTable:                value("APP_TABLE", "imano-app"),
		UsersTable:              value("USERS_TABLE", "imano-users"),
		UserGoogleAccountsTable: value("USER_GOOGLE_ACCOUNTS_TABLE", "imano-user-google-accounts"),
		PlacesTable:             value("PLACES_TABLE", "imano-places"),
		UserRulesTable:          value("USER_RULES_TABLE", "imano-user-rules"),
		Bucket:                  value("S3_BUCKET", "imano-local"),
	}
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
