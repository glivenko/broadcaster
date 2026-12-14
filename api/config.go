package main

import (
	"fmt"

	"github.com/spf13/viper"
)

type AppConfig struct {
	Port int `mapstructure:"PORT"`
}

func LoadConfig() (AppConfig, error) {
	var cfg AppConfig

	viper.SetConfigFile(".env")
	viper.SetConfigType("env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return AppConfig{}, err
	}

	if err := viper.Unmarshal(&cfg); err != nil {
		return AppConfig{}, err
	}
	fmt.Printf("Config: %+v\n", cfg)
	return cfg, nil
}
