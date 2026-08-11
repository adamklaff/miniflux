// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"crypto/subtle"
	"encoding/xml"
	"fmt"
	"net/http"
	"time"

	"miniflux.app/v2/internal/config"
)

const sharedFavoritesFeedLimit = 100

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	XMLNS   string      `xml:"xmlns,attr"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
	Type string `xml:"type,attr,omitempty"`
}

type atomEntry struct {
	Title   string       `xml:"title"`
	ID      string       `xml:"id"`
	Updated string       `xml:"updated"`
	Links   []atomLink   `xml:"link"`
	Author  *atomAuthor  `xml:"author,omitempty"`
	Content *atomContent `xml:"content,omitempty"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	Body string `xml:",chardata"`
}

func (h *handler) showSharedFavoritesFeed(w http.ResponseWriter, r *http.Request) {
	expectedToken, err := h.store.FavoritesFeedToken()
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	providedToken := r.PathValue("token")
	if expectedToken == "" || subtle.ConstantTimeCompare([]byte(providedToken), []byte(expectedToken)) != 1 {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}

	favorites, err := h.store.SharedFavorites(sharedFavoritesFeedLimit)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	feedURL := config.Opts.RootURL() + h.routePath("/directory/favorites/%s/feed.xml", expectedToken)

	feed := atomFeed{
		XMLNS:   "http://www.w3.org/2005/Atom",
		Title:   "Shared Favorites",
		ID:      feedURL,
		Updated: time.Now().UTC().Format(time.RFC3339),
		Links: []atomLink{
			{Href: feedURL, Rel: "self", Type: "application/atom+xml"},
		},
	}

	if len(favorites) > 0 {
		feed.Updated = favorites[0].StarredAt.UTC().Format(time.RFC3339)
	}

	for _, favorite := range favorites {
		entry := atomEntry{
			Title:   fmt.Sprintf("[%s] %s", favorite.StarredBy, favorite.Title),
			ID:      favorite.URL,
			Updated: favorite.StarredAt.UTC().Format(time.RFC3339),
			Links:   []atomLink{{Href: favorite.URL, Rel: "alternate"}},
		}
		if favorite.Author != "" {
			entry.Author = &atomAuthor{Name: favorite.Author}
		}
		if favorite.Content != "" {
			entry.Content = &atomContent{Type: "html", Body: favorite.Content}
		}
		feed.Entries = append(feed.Entries, entry)
	}

	output, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(xml.Header))
	w.Write(output)
}
