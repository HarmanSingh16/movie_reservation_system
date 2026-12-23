package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var Unavailable = errors.New("catalogue provider unavailable")

type Movie struct {
	ExternalID        int64
	Title, Overview   string
	ReleaseDate       *time.Time
	Runtime           *int
	Genres, Languages []string
}

type Provider interface {
	Movie(context.Context, int64) (Movie, error)
}

type TMDB struct{ Token string }

func (t TMDB) Movie(ctx context.Context, id int64) (Movie, error) {
	if t.Token == "" || id <= 0 {
		return Movie{}, Unavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.themoviedb.org/3/movie/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return Movie{}, Unavailable
	}
	req.Header.Set("Authorization", "Bearer "+t.Token)
	req.Header.Set("Accept", "application/json")
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return Movie{}, Unavailable
	}
	defer res.Body.Close()
	var data struct {
		ID               int64
		Title, Overview  string
		Adult            bool
		Release          string `json:"release_date"`
		OriginalLanguage string `json:"original_language"`
		Runtime          int
		Genres           []struct{ Name string }
		Languages        []struct {
			Code string `json:"iso_639_1"`
		} `json:"spoken_languages"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data) != nil ||
		data.ID != id || strings.TrimSpace(data.Title) == "" || data.Adult {
		return Movie{}, Unavailable
	}
	m := Movie{ExternalID: id, Title: data.Title, Overview: data.Overview}
	if date, err := time.Parse("2006-01-02", data.Release); err == nil {
		m.ReleaseDate = &date
	}
	if data.Runtime > 0 {
		m.Runtime = &data.Runtime
	}
	for _, g := range data.Genres {
		if g.Name != "" {
			m.Genres = append(m.Genres, g.Name)
		}
	}
	if data.OriginalLanguage != "" {
		m.Languages = append(m.Languages, data.OriginalLanguage)
	}
	for _, l := range data.Languages {
		if l.Code != "" {
			m.Languages = append(m.Languages, l.Code)
		}
	}
	return m, nil
}
