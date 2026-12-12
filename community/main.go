package main

import (
	"nalakarsa/community/database"
	"nalakarsa/internal/boot"
)

func main() {
	boot.Run("community", Configure, database.Migrate)
}
