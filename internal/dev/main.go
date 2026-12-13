package main

import (
	"github.com/Harry2687/bitmagnet-ng/internal/dev/app"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	app.New().Run()
}
