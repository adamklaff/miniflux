// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
	"miniflux.app/v2/internal/proxyrotator"
	"miniflux.app/v2/internal/reader/fetcher"
	"miniflux.app/v2/internal/reader/parser"
	"miniflux.app/v2/internal/reader/sanitizer"
	"miniflux.app/v2/internal/ui/view"
)

const directoryPreviewMaxEntries = 10

type directoryPreviewItem struct {
	Title   string
	URL     string
	Date    time.Time
	Excerpt string
}

func (h *handler) showDirectoryPreviewPage(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	directoryFeed, err := h.store.DirectoryFeedByID(request.RouteInt64Param(r, "directoryFeedID"))
	if err != nil {
		response.HTMLNotFound(w, r)
		return
	}

	v := view.New(h.tpl, r)
	v.Set("menu", "directory")
	v.Set("user", user)
	navMetadata, _ := h.store.GetNavMetadata(user.ID)
	v.Set("countUnread", navMetadata.CountUnread)
	v.Set("countErrorFeeds", navMetadata.CountErrorFeeds)
	v.Set("hasSaveEntry", navMetadata.HasSaveEntry)
	v.Set("directoryFeed", directoryFeed)

	requestBuilder := fetcher.NewRequestBuilder().
		WithUserAgent("", config.Opts.HTTPClientUserAgent()).
		WithTimeout(config.Opts.HTTPClientTimeout()).
		WithProxyRotator(proxyrotator.ProxyRotatorInstance).
		WithCustomApplicationProxyURL(config.Opts.HTTPClientProxyURL())

	responseHandler := fetcher.NewResponseHandler(requestBuilder.ExecuteRequest(directoryFeed.FeedURL))
	defer responseHandler.Close()

	if localizedError := responseHandler.LocalizedError(); localizedError != nil {
		v.Set("previewError", localizedError.Error().Error())
		response.HTML(w, r, v.Render("directory_preview"))
		return
	}

	responseBody, localizedError := responseHandler.ReadBody(config.Opts.HTTPClientMaxBodySize())
	if localizedError != nil {
		v.Set("previewError", localizedError.Error().Error())
		response.HTML(w, r, v.Render("directory_preview"))
		return
	}

	parsedFeed, parseErr := parser.ParseFeed(responseHandler.EffectiveURL(), bytes.NewReader(responseBody))
	if parseErr != nil {
		v.Set("previewError", parseErr.Error())
		response.HTML(w, r, v.Render("directory_preview"))
		return
	}

	items := make([]directoryPreviewItem, 0, directoryPreviewMaxEntries)
	for _, entry := range parsedFeed.Entries {
		if len(items) >= directoryPreviewMaxEntries {
			break
		}
		items = append(items, directoryPreviewItem{
			Title:   entry.Title,
			URL:     entry.URL,
			Date:    entry.Date,
			Excerpt: previewExcerpt(entry.Content),
		})
	}

	v.Set("previewFeedTitle", parsedFeed.Title)
	v.Set("previewItems", items)

	response.HTML(w, r, v.Render("directory_preview"))
}

func previewExcerpt(content string) string {
	text := strings.Join(strings.Fields(sanitizer.StripTags(content)), " ")
	runes := []rune(text)
	if len(runes) > 300 {
		return string(runes[:300]) + "…"
	}
	return text
}
