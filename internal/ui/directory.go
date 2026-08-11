// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ui // import "miniflux.app/v2/internal/ui"

import (
	"errors"
	"net/http"
	"strings"

	"miniflux.app/v2/internal/config"
	"miniflux.app/v2/internal/http/request"
	"miniflux.app/v2/internal/http/response"
	"miniflux.app/v2/internal/model"
	"miniflux.app/v2/internal/ui/view"
)

func (h *handler) showDirectoryPage(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	v := view.New(h.tpl, r)
	v.Set("menu", "directory")
	v.Set("user", user)
	navMetadata, _ := h.store.GetNavMetadata(user.ID)
	v.Set("countUnread", navMetadata.CountUnread)
	v.Set("countErrorFeeds", navMetadata.CountErrorFeeds)
	v.Set("hasSaveEntry", navMetadata.HasSaveEntry)

	categories, err := h.store.DirectoryFeeds(user.ID)
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	token, err := h.store.FavoritesFeedToken()
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	total := 0
	for _, category := range categories {
		total += len(category.Feeds)
	}

	v.Set("directoryCategories", categories)
	v.Set("total", total)
	v.Set("favoritesFeedURL", config.Opts.RootURL()+h.routePath("/directory/favorites/%s/feed.xml", token))

	response.HTML(w, r, v.Render("directory"))
}

func (h *handler) showDirectoryAddPage(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	v := view.New(h.tpl, r)
	v.Set("menu", "directory")
	v.Set("user", user)
	navMetadata, _ := h.store.GetNavMetadata(user.ID)
	v.Set("countUnread", navMetadata.CountUnread)
	v.Set("countErrorFeeds", navMetadata.CountErrorFeeds)
	v.Set("hasSaveEntry", navMetadata.HasSaveEntry)

	feeds, err := h.store.Feeds(user.ID)
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	labels, err := h.store.DirectoryCategoryLabels()
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	v.Set("ownFeeds", feeds)
	v.Set("categoryLabels", labels)

	response.HTML(w, r, v.Render("directory_add"))
}

func (h *handler) submitDirectoryAdd(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	directoryFeed := &model.DirectoryFeed{
		Category:  strings.TrimSpace(r.FormValue("category")),
		Notes:     strings.TrimSpace(r.FormValue("notes")),
		AddedByID: user.ID,
	}
	if directoryFeed.Category == "" {
		directoryFeed.Category = "Uncategorized"
	}

	if feedID := request.FormInt64Value(r, "feed_id"); feedID > 0 {
		ownFeed, storeErr := h.store.FeedByID(user.ID, feedID)
		if storeErr != nil || ownFeed == nil {
			response.HTMLServerError(w, r, errors.New("directory: unable to find the selected feed"))
			return
		}
		directoryFeed.FeedURL = ownFeed.FeedURL
		directoryFeed.SiteURL = ownFeed.SiteURL
		directoryFeed.Title = ownFeed.Title
	} else {
		directoryFeed.FeedURL = strings.TrimSpace(r.FormValue("feed_url"))
		directoryFeed.SiteURL = strings.TrimSpace(r.FormValue("site_url"))
		directoryFeed.Title = strings.TrimSpace(r.FormValue("title"))
	}

	if directoryFeed.FeedURL == "" || directoryFeed.Title == "" {
		h.flashError(r, "A feed URL and a title are required.")
		response.HTMLRedirect(w, r, h.routePath("/directory/add"))
		return
	}

	_, created, err := h.store.CreateDirectoryFeed(directoryFeed)
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	if created {
		h.flashMessage(r, "Feed added to the directory.")
	} else {
		h.flashMessage(r, "That feed is already in the directory.")
	}
	response.HTMLRedirect(w, r, h.routePath("/directory"))
}

func (h *handler) showDirectoryEditPage(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	v := view.New(h.tpl, r)
	v.Set("menu", "directory")
	v.Set("user", user)
	navMetadata, _ := h.store.GetNavMetadata(user.ID)
	v.Set("countUnread", navMetadata.CountUnread)
	v.Set("countErrorFeeds", navMetadata.CountErrorFeeds)
	v.Set("hasSaveEntry", navMetadata.HasSaveEntry)

	directoryFeed, err := h.store.DirectoryFeedByID(request.RouteInt64Param(r, "directoryFeedID"))
	if err != nil {
		response.HTMLNotFound(w, r)
		return
	}

	labels, err := h.store.DirectoryCategoryLabels()
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	v.Set("directoryFeed", directoryFeed)
	v.Set("categoryLabels", labels)

	response.HTML(w, r, v.Render("directory_edit"))
}

func (h *handler) updateDirectoryFeed(w http.ResponseWriter, r *http.Request) {
	directoryFeedID := request.RouteInt64Param(r, "directoryFeedID")
	title := strings.TrimSpace(r.FormValue("title"))
	category := strings.TrimSpace(r.FormValue("category"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	if title == "" {
		h.flashError(r, "The title cannot be empty.")
		response.HTMLRedirect(w, r, h.routePath("/directory/%d/edit", directoryFeedID))
		return
	}
	if category == "" {
		category = "Uncategorized"
	}

	if err := h.store.UpdateDirectoryFeed(directoryFeedID, title, category, notes); err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	response.HTMLRedirect(w, r, h.routePath("/directory"))
}

func (h *handler) removeDirectoryFeed(w http.ResponseWriter, r *http.Request) {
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

	if !user.IsAdmin && directoryFeed.AddedByID != user.ID {
		response.HTMLForbidden(w, r)
		return
	}

	if err := h.store.RemoveDirectoryFeed(directoryFeed.ID); err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	response.HTMLRedirect(w, r, h.routePath("/directory"))
}

func (h *handler) toggleDirectoryVote(w http.ResponseWriter, r *http.Request) {
	if err := h.store.ToggleDirectoryVote(
		request.RouteInt64Param(r, "directoryFeedID"),
		request.UserID(r),
	); err != nil {
		response.HTMLServerError(w, r, err)
		return
	}
	response.HTMLRedirect(w, r, h.routePath("/directory"))
}

func (h *handler) regenerateFavoritesFeedToken(w http.ResponseWriter, r *http.Request) {
	user, err := h.store.UserByID(request.UserID(r))
	if err != nil {
		response.HTMLServerError(w, r, err)
		return
	}
	if !user.IsAdmin {
		response.HTMLForbidden(w, r)
		return
	}

	if err := h.store.RegenerateFavoritesFeedToken(); err != nil {
		response.HTMLServerError(w, r, err)
		return
	}

	h.flashMessage(r, "Favorites feed URL regenerated. Update your subscriptions.")
	response.HTMLRedirect(w, r, h.routePath("/directory"))
}

func (h *handler) flashMessage(r *http.Request, message string) {
	if session := request.WebSession(r); session != nil {
		session.SetSuccessMessage(message)
	}
}

func (h *handler) flashError(r *http.Request, message string) {
	if session := request.WebSession(r); session != nil {
		session.SetErrorMessage(message)
	}
}
