// Package config 读取数据面启动配置。M1 仅使用环境变量，后续接入配置中心。
package config

import "os"

type Config struct {
	Addr     string
	RegionID string
	Version  string
}

func Load() Config {
	return Config{
		Addr:     env("DATA_PLANE_ADDR", ":8081"),
		RegionID: env("REGION_ID", "region-local"),
		Version:  env("SERVICE_VERSION", "0.1.0"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
