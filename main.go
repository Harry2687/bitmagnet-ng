package main

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/app"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	app.New().Run()
}
