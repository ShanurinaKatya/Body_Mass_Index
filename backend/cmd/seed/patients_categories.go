package main

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"flag"
	"math/rand"
	"time"

	"patients_categories/internal/app/ds"
	"patients_categories/internal/app/dsn"

	"github.com/go-faker/faker/v4"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	count := flag.Int("count", 100000, "количество генерируемых услуг")
	username := flag.String("user", "admin", "логин создателя услуг")
	password := flag.String("password", "123456", "пароль, если пользователя нужно создать")
	flag.Parse()

	if err := godotenv.Load(); err != nil {
		logrus.Info(".env file not found, using defaults")
	}

	db, err := gorm.Open(postgres.Open(dsn.FromEnv()), &gorm.Config{})
	if err != nil {
		logrus.Fatal("failed to connect database:", err)
	}

	creator, err := ensureUser(db, *username, *password)
	if err != nil {
		logrus.Fatal("failed to get or create user:", err)
	}
	logrus.Infof("creator: id=%d username=%s", creator.ID, creator.Username)

	const batchSize = 1000
	created := 0
	for created < *count {
		size := batchSize
		if remaining := *count - created; remaining < size {
			size = remaining
		}

		services := make([]ds.PatientsCategorie, 0, size)
		for i := 0; i < size; i++ {
			services = append(services, ds.PatientsCategorie{
				Name:        faker.Name(),
				Description: faker.Sentence(),
				Status:      "published",
				Age:         rand.Intn(100),
				Weight:      float64(rand.Intn(12000)+3000) / 100,
				UserID:      creator.ID,
				CreatedAt:   randomDate(),
				UpdatedAt:   randomDate(),
			})
		}

		if err := db.CreateInBatches(services, batchSize).Error; err != nil {
			logrus.Fatal("could not create services:", err)
		}

		created += size
		if created%10000 == 0 {
			logrus.Infof("created %d/%d", created, *count)
		}
	}

	logrus.Infof("seed completed: %d services created", created)
}

func ensureUser(db *gorm.DB, username, password string) (ds.User, error) {
	var user ds.User
	err := db.Where("username = ?", username).First(&user).Error
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return ds.User{}, err
	}

	user = ds.User{
		Username:     username,
		PasswordHash: sha1Hex(password),
	}
	if err := db.Create(&user).Error; err != nil {
		return ds.User{}, err
	}
	return user, nil
}

func sha1Hex(s string) string {
	h := sha1.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}

func randomDate() time.Time {
	return time.Now().Add(-time.Duration(rand.Intn(365*24)) * time.Hour)
}
