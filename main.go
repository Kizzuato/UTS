package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

type Report struct {
	ID           int       `json:"id"`
	Lokasi       string    `json:"lokasi"`
	Deskripsi    string    `json:"deskripsi"`
	NamaFile     string    `json:"nama_file"`
	UkuranFile   int64     `json:"ukuran_file"`
	FotoURL      string    `json:"foto_url"`
	TanggalLapor time.Time `json:"tanggal_lapor"`
}

var db *sql.DB
var s3Client *s3.Client
var bucketName string
var region string

func initDB() {
	user := os.Getenv("DB_USER")
	pass := os.Getenv("DB_PASSWORD")
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	name := os.Getenv("DB_NAME")

	if port == "" {
		port = "3306"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true", user, pass, host, port, name)

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("Error opening database: %v", err)
	}

	for i := 0; i < 10; i++ {
		err = db.Ping()
		if err == nil {
			break
		}
		log.Printf("Connecting to RDS... (%d/10)", i+1)
		time.Sleep(3 * time.Second)
	}

	if err != nil {
		log.Fatalf("Could not connect to RDS: %v", err)
	}

	// Menyesuaikan Struktur Tabel sesuai request USER
	createTableQuery := `
	CREATE TABLE IF NOT EXISTS reports (
		id INT AUTO_INCREMENT PRIMARY KEY,
		lokasi TEXT,
		deskripsi TEXT,
		nama_file VARCHAR(255),
		ukuran_file INT,
		foto_url VARCHAR(255),
		tanggal_lapor TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`

	_, err = db.Exec(createTableQuery)
	if err != nil {
		log.Fatalf("Error creating table: %v", err)
	}
}

func initS3() {
	region = os.Getenv("AWS_REGION")
	bucketName = os.Getenv("S3_BUCKET_NAME")

	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(region))
	if err != nil {
		log.Fatalf("unable to load SDK config, %v", err)
	}

	s3Client = s3.NewFromConfig(cfg)
}

func main() {
	// Load .env file jika ada
	err := godotenv.Load()
	if err != nil {
		log.Println("⚠️ File .env tidak ditemukan, menggunakan variabel sistem.")
	}

	initDB()
	initS3()

	r := gin.Default()
	r.StaticFile("/", "./index.html")
	r.StaticFile("/history", "./riwayat.html") // Halaman baru
	r.POST("/lapor", handleLapor)
	r.GET("/riwayat", handleRiwayat)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	r.Run(":" + port)
}

func handleLapor(c *gin.Context) {
	// Menangkap koordinat dari frontend
	lat := c.PostForm("latitude")
	lng := c.PostForm("longitude")
	alamat := c.PostForm("lokasi")

	// Jika ada koordinat, gabungkan ke field lokasi sesuai deskripsi USER
	lokasiFinal := alamat
	if lat != "" && lng != "" {
		lokasiFinal = fmt.Sprintf("%s (GPS: %s, %s)", alamat, lat, lng)
	}

	deskripsi := c.PostForm("deskripsi")
	file, err := c.FormFile("foto")

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Foto wajib diunggah"})
		return
	}

	// Meta data file
	namaFileAsli := file.Filename
	ukuranFile := file.Size
	fileNameS3 := fmt.Sprintf("%d-%s", time.Now().Unix(), uuid.New().String())

	openedFile, _ := file.Open()
	defer openedFile.Close()

	// Upload ke S3
	_, err = s3Client.PutObject(context.TODO(), &s3.PutObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(fileNameS3),
		Body:   openedFile,
		ACL:    "public-read",
	})

	if err != nil {
		fmt.Println("❌ S3 ERROR:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "S3 Upload Error"})
		return
	}

	fotoURL := fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", bucketName, region, fileNameS3)

	// Simpan ke Database sesuai struktur baru
	_, err = db.Exec("INSERT INTO reports (lokasi, deskripsi, nama_file, ukuran_file, foto_url, tanggal_lapor) VALUES (?, ?, ?, ?, ?, ?)",
		lokasiFinal, deskripsi, namaFileAsli, ukuranFile, fotoURL, time.Now())

	if err != nil {
		fmt.Println("❌ DATABASE ERROR:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "DB Error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Laporan berhasil terkirim"})
}

func handleRiwayat(c *gin.Context) {
	rows, err := db.Query("SELECT id, lokasi, deskripsi, nama_file, ukuran_file, foto_url, tanggal_lapor FROM reports ORDER BY tanggal_lapor DESC")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fetch Error"})
		return
	}
	defer rows.Close()

	var reports []Report = []Report{}
	for rows.Next() {
		var r Report
		rows.Scan(&r.ID, &r.Lokasi, &r.Deskripsi, &r.NamaFile, &r.UkuranFile, &r.FotoURL, &r.TanggalLapor)
		reports = append(reports, r)
	}

	c.JSON(http.StatusOK, reports)
}
