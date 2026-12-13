package main

import (
	"github.com/Harry2687/bitmagnet-ng/internal/app"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	app.New().Run()
}
