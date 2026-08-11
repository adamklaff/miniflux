// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model // import "miniflux.app/v2/internal/model"

import "time"

// DirectoryFeed represents a feed shared in the community directory.
type DirectoryFeed struct {
	ID         int64
	FeedURL    string
	SiteURL    string
	Title      string
	Category   string
	Notes      string
	AddedBy    string
	AddedByID  int64
	CreatedAt  time.Time
	Votes      int
	Voted      bool
	Subscribed bool
}

// DirectoryCategory groups directory feeds under a shared category label.
type DirectoryCategory struct {
	Name  string
	Feeds []*DirectoryFeed
}

// SharedFavorite represents a de-duplicated entry starred by at least one user.
type SharedFavorite struct {
	ID        int64
	URL       string
	Title     string
	Author    string
	Content   string
	SiteName  string
	StarredBy string
	StarredAt time.Time
}
