package main

import (
	"github.com/kumo-go/melon/core/logs"
	"github.com/kumo-go/melon/web"
)

func main() {
	// be careful about the work directory
	val, _ := web.AppConfig.String("name")
	logs.Info("auto load config name is", val)
}
