// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage // import "miniflux.app/v2/internal/storage"

import (
	"fmt"
	"net/url"
	"strings"

	"miniflux.app/v2/internal/model"
)

// CanonicalFeedURL normalizes a feed URL so duplicates collapse to one directory entry.
func CanonicalFeedURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return rawURL
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	if (parsed.Scheme == "http" && strings.HasSuffix(parsed.Host, ":80")) ||
		(parsed.Scheme == "https" && strings.HasSuffix(parsed.Host, ":443")) {
		parsed.Host = parsed.Host[:strings.LastIndex(parsed.Host, ":")]
	}
	return parsed.String()
}

// DirectoryFeeds returns all directory feeds grouped by category, sorted by votes.
func (s *Storage) DirectoryFeeds(userID int64) ([]*model.DirectoryCategory, error) {
	query := `
		SELECT
			df.id,
			df.feed_url,
			df.site_url,
			df.title,
			df.category,
			df.notes,
			COALESCE(df.added_by, 0),
			COALESCE(u.username, ''),
			df.created_at,
			(SELECT count(*) FROM directory_votes v WHERE v.directory_feed_id = df.id) AS votes,
			EXISTS(SELECT 1 FROM directory_votes v WHERE v.directory_feed_id = df.id AND v.user_id = $1) AS voted,
			EXISTS(SELECT 1 FROM feeds f WHERE f.user_id = $1 AND f.feed_url = df.feed_url) AS subscribed
		FROM directory_feeds df
			LEFT JOIN users u ON u.id = df.added_by
		ORDER BY lower(df.category) ASC, votes DESC, lower(df.title) ASC
	`
	rows, err := s.db.Query(query, userID)
	if err != nil {
		return nil, fmt.Errorf(`store: unable to fetch directory feeds: %v`, err)
	}
	defer rows.Close()

	var categories []*model.DirectoryCategory
	var current *model.DirectoryCategory
	for rows.Next() {
		feed := &model.DirectoryFeed{}
		if err := rows.Scan(
			&feed.ID,
			&feed.FeedURL,
			&feed.SiteURL,
			&feed.Title,
			&feed.Category,
			&feed.Notes,
			&feed.AddedByID,
			&feed.AddedBy,
			&feed.CreatedAt,
			&feed.Votes,
			&feed.Voted,
			&feed.Subscribed,
		); err != nil {
			return nil, fmt.Errorf(`store: unable to scan directory feed: %v`, err)
		}
		if current == nil || current.Name != feed.Category {
			current = &model.DirectoryCategory{Name: feed.Category}
			categories = append(categories, current)
		}
		current.Feeds = append(current.Feeds, feed)
	}
	return categories, rows.Err()
}

// DirectoryFeedByID returns a single directory feed.
func (s *Storage) DirectoryFeedByID(directoryFeedID int64) (*model.DirectoryFeed, error) {
	query := `
		SELECT
			df.id, df.feed_url, df.site_url, df.title, df.category, df.notes,
			COALESCE(df.added_by, 0), COALESCE(u.username, ''), df.created_at
		FROM directory_feeds df
			LEFT JOIN users u ON u.id = df.added_by
		WHERE df.id = $1
	`
	feed := &model.DirectoryFeed{}
	err := s.db.QueryRow(query, directoryFeedID).Scan(
		&feed.ID,
		&feed.FeedURL,
		&feed.SiteURL,
		&feed.Title,
		&feed.Category,
		&feed.Notes,
		&feed.AddedByID,
		&feed.AddedBy,
		&feed.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf(`store: unable to fetch directory feed #%d: %v`, directoryFeedID, err)
	}
	return feed, nil
}

// DirectoryCategoryLabels returns the distinct category labels already used in the directory.
func (s *Storage) DirectoryCategoryLabels() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT category FROM directory_feeds ORDER BY category ASC`)
	if err != nil {
		return nil, fmt.Errorf(`store: unable to fetch directory categories: %v`, err)
	}
	defer rows.Close()

	var labels []string
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, err
		}
		labels = append(labels, label)
	}
	return labels, rows.Err()
}

// CreateDirectoryFeed inserts a feed into the directory. If the canonical URL
// already exists, the existing entry's ID is returned and created is false.
func (s *Storage) CreateDirectoryFeed(feed *model.DirectoryFeed) (directoryFeedID int64, created bool, err error) {
	canonicalURL := CanonicalFeedURL(feed.FeedURL)

	err = s.db.QueryRow(`SELECT id FROM directory_feeds WHERE feed_url = $1`, canonicalURL).Scan(&directoryFeedID)
	if err == nil {
		return directoryFeedID, false, nil
	}

	query := `
		INSERT INTO directory_feeds (feed_url, site_url, title, category, notes, added_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (feed_url) DO UPDATE SET feed_url = EXCLUDED.feed_url
		RETURNING id
	`
	err = s.db.QueryRow(
		query,
		canonicalURL,
		feed.SiteURL,
		feed.Title,
		feed.Category,
		feed.Notes,
		feed.AddedByID,
	).Scan(&directoryFeedID)
	if err != nil {
		return 0, false, fmt.Errorf(`store: unable to create directory feed: %v`, err)
	}
	return directoryFeedID, true, nil
}

// UpdateDirectoryFeed updates the shared metadata of a directory feed.
func (s *Storage) UpdateDirectoryFeed(directoryFeedID int64, title, category, notes string) error {
	query := `UPDATE directory_feeds SET title=$1, category=$2, notes=$3 WHERE id=$4`
	if _, err := s.db.Exec(query, title, category, notes, directoryFeedID); err != nil {
		return fmt.Errorf(`store: unable to update directory feed #%d: %v`, directoryFeedID, err)
	}
	return nil
}

// RemoveDirectoryFeed deletes a directory feed and its votes.
func (s *Storage) RemoveDirectoryFeed(directoryFeedID int64) error {
	if _, err := s.db.Exec(`DELETE FROM directory_feeds WHERE id=$1`, directoryFeedID); err != nil {
		return fmt.Errorf(`store: unable to remove directory feed #%d: %v`, directoryFeedID, err)
	}
	return nil
}

// ToggleDirectoryVote adds or removes the user's upvote on a directory feed.
func (s *Storage) ToggleDirectoryVote(directoryFeedID, userID int64) error {
	result, err := s.db.Exec(
		`DELETE FROM directory_votes WHERE directory_feed_id=$1 AND user_id=$2`,
		directoryFeedID,
		userID,
	)
	if err != nil {
		return fmt.Errorf(`store: unable to toggle directory vote: %v`, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf(`store: unable to toggle directory vote: %v`, err)
	}
	if count > 0 {
		return nil
	}
	_, err = s.db.Exec(
		`INSERT INTO directory_votes (directory_feed_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		directoryFeedID,
		userID,
	)
	if err != nil {
		return fmt.Errorf(`store: unable to toggle directory vote: %v`, err)
	}
	return nil
}
