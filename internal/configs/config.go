package configs

import (
	"time"
)

type AppConfig struct {
	LogLevel   string `envconfig:"LOG_LEVEL" required:"true"`
	Rest       Rest
	PostgreSQL PostgreSQL
	RabbitMQ   RabbitMQ
}

type Rest struct {
	ListenAddress string        `envconfig:"PORT" required:"true"`
	WriteTimeout  time.Duration `envconfig:"WRITE_TIMEOUT" required:"true"`
	ServerName    string        `envconfig:"SERVER_NAME" required:"true"`
}

type PostgreSQL struct {
	Host                string        `envconfig:"POSTGRES_HOST" required:"true"`
	Port                int           `envconfig:"POSTGRES_PORT" required:"true"`
	Name                string        `envconfig:"POSTGRES_DB" required:"true"`
	User                string        `envconfig:"POSTGRES_USER" required:"true"`
	Password            string        `envconfig:"POSTGRES_PASSWORD" required:"true"`
	SSLMode             string        `envconfig:"POSTGRES_SSLMODE" default:"disable"`
	PoolMaxConns        int           `envconfig:"DB_POOL_MAX_CONNS" default:"5"`
	PoolMaxConnLifetime time.Duration `envconfig:"DB_POOL_MAX_CONN_LIFETIME" default:"180s"`
	PoolMaxConnIdleTime time.Duration `envconfig:"DB_POOL_MAX_CONN_IDLE_TIME" default:"100s"`
}

type RabbitMQ struct {
	URL          string `envconfig:"RABBITMQ_URL" required:"true"`
	Queue        string `envconfig:"RABBITMQ_QUEUE" required:"true"`
	Exchange     string `envconfig:"RABBITMQ_EXCHANGE" required:"true"`
	ExchangeType string `envconfig:"RABBITMQ_EXCHANGE_TYPE" default:"x-delayed-message"`
	RoutingKey   string `envconfig:"RABBITMQ_ROUTING_KEY" required:"true"`
}
