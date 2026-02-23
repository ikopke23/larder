package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	dbphoto "github.com/ikopke23/larder/db/photo"
	dbrecipe "github.com/ikopke23/larder/db/recipe"
	"github.com/ikopke23/larder/models"
)

func handleListPhotos(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")
	photos, err := dbphoto.ListPhotosForRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list photos")
		return
	}
	if photos == nil {
		photos = []models.RecipePhoto{}
	}
	writeJSON(w, http.StatusOK, photos)
}

func handleUploadPhoto(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "rid")

	existing, err := dbrecipe.GetRecipe(conn, rid)
	if err != nil {
		writeError(w, http.StatusNotFound, "recipe not found")
		return
	}
	uid := getUID(r)
	if existing.AuthorUID != uid {
		writeError(w, http.StatusForbidden, "not the author")
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "failed to parse multipart form")
		return
	}

	file, header, err := r.FormFile("photo")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing photo field")
		return
	}
	defer file.Close()

	salt, err := generateSalt()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate filename")
		return
	}
	filename := fmt.Sprintf("%s_%s", salt, filepath.Base(header.Filename))

	if err := os.MkdirAll("./uploads", 0755); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create uploads directory")
		return
	}

	dst, err := os.Create(filepath.Join("./uploads", filename))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save file")
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to write file")
		return
	}

	link := "/uploads/" + filename
	photo, err := dbphoto.AddPhoto(conn, rid, header.Filename, link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save photo record")
		return
	}

	writeJSON(w, http.StatusCreated, photo)
}
