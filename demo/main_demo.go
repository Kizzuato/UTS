package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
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

func initDB() {
	var err error
	db, err = sql.Open("sqlite3", "./demo_reports.db")
	if err != nil {
		log.Fatal(err)
	}

	createTableQuery := `
	CREATE TABLE IF NOT EXISTS reports (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		lokasi TEXT,
		deskripsi TEXT,
		nama_file VARCHAR(255),
		ukuran_file INTEGER,
		foto_url VARCHAR(255),
		tanggal_lapor TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`

	_, err = db.Exec(createTableQuery)
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	initDB()
	os.MkdirAll("./uploads", os.ModePerm)

	r := gin.Default()
	r.StaticFile("/", "./index.html")
	r.StaticFile("/history", "./riwayat.html")
	r.Static("/uploads", "./uploads")
	r.POST("/lapor", handleLapor)
	r.GET("/riwayat", handleRiwayat)

	log.Printf("Demo Server running on :8080")
	r.Run(":8080")
}

func handleLapor(c *gin.Context) {
	lat := c.PostForm("latitude")
	lng := c.PostForm("longitude")
	alamat := c.PostForm("lokasi")
	
	lokasiFinal := alamat
	if lat != "" && lng != "" {
		lokasiFinal = fmt.Sprintf("%s (Koordinat: %s, %s)", alamat, lat, lng)
	}

	deskripsi := c.PostForm("deskripsi")
	file, err := c.FormFile("foto")

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Foto required"})
		return
	}

	namaFileS3 := fmt.Sprintf("%d-%s", time.Now().Unix(), uuid.New().String())
	savePath := filepath.Join("./uploads", namaFileS3)
	
	if err := c.SaveUploadedFile(file, savePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Save error"})
		return
	}

	fotoURL := fmt.Sprintf("/uploads/%s", namaFileS3)

	_, err = db.Exec("INSERT INTO reports (lokasi, deskripsi, nama_file, ukuran_file, foto_url, tanggal_lapor) VALUES (?, ?, ?, ?, ?, ?)",
		lokasiFinal, deskripsi, file.Filename, file.Size, fotoURL, time.Now())

	if err != nil {
		log.Printf("DATABASE ERROR: %v", err) // BARIS LOG UNTUK DEBUGGING
		c.JSON(http.StatusInternalServerError, gin.H{"error": "DB error: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Laporan terkirim (Demo)"})
}

func handleRiwayat(c *gin.Context) {
	rows, err := db.Query("SELECT id, lokasi, deskripsi, nama_file, ukuran_file, foto_url, tanggal_lapor FROM reports ORDER BY tanggal_lapor DESC")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fetch error"})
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
