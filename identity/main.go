package main

import (
	"nalakarsa/identity/database"
	"nalakarsa/internal/boot"
)

func main() {
	boot.Run("identity", Configure, database.Migrate)
}
