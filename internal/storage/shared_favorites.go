// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage // import "miniflux.app/v2/internal/storage"

import (
	"fmt"

	"github.com/lib/pq"

	"miniflux.app/v2/internal/model"
)

// syncSharedFavorites reflects a starred-state change into the shared
// favorites tables. It is best-effort by design: callers log errors but do
// not fail the underlying star operation.
func (s *Storage) syncSharedFavorites(userID int64, entryIDs []int64, starred bool) error {
	if starred {
		return s.addSharedFavorites(userID, entryIDs)
	}
	return s.removeSharedFavorites(userID, entryIDs)
}

// addSharedFavorites snapshots the given entries into shared_favorites (first
// user wins, de-duplicated by URL) and records the user as a starrer.
func (s *Storage) addSharedFavorites(userID int64, entryIDs []int64) error {
	query := `
		WITH selected AS (
			SELECT e.url, e.hash, e.title, e.author, e.content, f.title AS site_name
			FROM entries e
				JOIN feeds f ON f.id = e.feed_id
			WHERE e.user_id = $1 AND e.id = ANY($2) AND e.url <> ''
		), upserted AS (
			INSERT INTO shared_favorites (url, hash, title, author, content, site_name)
			SELECT url, hash, title, author, content, site_name FROM selected
			ON CONFLICT (url) DO UPDATE SET url = EXCLUDED.url
			RETURNING id
		)
		INSERT INTO shared_favorite_users (shared_favorite_id, user_id)
		SELECT id, $1 FROM upserted
		ON CONFLICT DO NOTHING
	`
	if _, err := s.db.Exec(query, userID, pq.Array(entryIDs)); err != nil {
		return fmt.Errorf(`store: unable to add shared favorites for entries %v: %v`, entryIDs, err)
	}
	return nil
}

// removeSharedFavorites removes the user as a starrer of the given entries,
// and deletes the shared favorite entirely once no starrers remain.
func (s *Storage) removeSharedFavorites(userID int64, entryIDs []int64) error {
	query := `
		WITH selected AS (
			SELECT url FROM entries WHERE user_id = $1 AND id = ANY($2) AND url <> ''
		), removed AS (
			DELETE FROM shared_favorite_users sfu
			USING shared_favorites sf
			WHERE sfu.shared_favorite_id = sf.id
				AND sfu.user_id = $1
				AND sf.url IN (SELECT url FROM selected)
		)
		DELETE FROM shared_favorites sf
		WHERE sf.url IN (SELECT url FROM selected)
			AND NOT EXISTS (
				SELECT 1 FROM shared_favorite_users u
				WHERE u.shared_favorite_id = sf.id AND u.user_id <> $1
			)
	`
	if _, err := s.db.Exec(query, userID, pq.Array(entryIDs)); err != nil {
		return fmt.Errorf(`store: unable to remove shared favorites for entries %v: %v`, entryIDs, err)
	}
	return nil
}

// SharedFavorites returns the most recent shared favorites. The starrer
// credited is the earliest remaining starrer, and the timestamp is theirs.
func (s *Storage) SharedFavorites(limit int) ([]*model.SharedFavorite, error) {
	query := `
		SELECT
			sf.id,
			sf.url,
			sf.title,
			sf.author,
			sf.content,
			sf.site_name,
			first_starrer.username,
			first_starrer.starred_at
		FROM shared_favorites sf
			JOIN LATERAL (
				SELECT u.username, sfu.starred_at
				FROM shared_favorite_users sfu
					JOIN users u ON u.id = sfu.user_id
				WHERE sfu.shared_favorite_id = sf.id
				ORDER BY sfu.starred_at ASC
				LIMIT 1
			) first_starrer ON true
		ORDER BY first_starrer.starred_at DESC
		LIMIT $1
	`
	rows, err := s.db.Query(query, limit)
	if err != nil {
		return nil, fmt.Errorf(`store: unable to fetch shared favorites: %v`, err)
	}
	defer rows.Close()

	var favorites []*model.SharedFavorite
	for rows.Next() {
		favorite := &model.SharedFavorite{}
		if err := rows.Scan(
			&favorite.ID,
			&favorite.URL,
			&favorite.Title,
			&favorite.Author,
			&favorite.Content,
			&favorite.SiteName,
			&favorite.StarredBy,
			&favorite.StarredAt,
		); err != nil {
			return nil, fmt.Errorf(`store: unable to scan shared favorite: %v`, err)
		}
		favorites = append(favorites, favorite)
	}
	return favorites, rows.Err()
}

// FavoritesFeedToken returns the secret token guarding the shared favorites feed URL.
func (s *Storage) FavoritesFeedToken() (string, error) {
	var token string
	err := s.db.QueryRow(`SELECT favorites_token FROM directory_settings WHERE id = 1`).Scan(&token)
	if err != nil {
		return "", fmt.Errorf(`store: unable to fetch favorites feed token: %v`, err)
	}
	return token, nil
}

// RegenerateFavoritesFeedToken rotates the shared favorites feed token.
func (s *Storage) RegenerateFavoritesFeedToken() error {
	query := `
		UPDATE directory_settings
		SET favorites_token = replace(gen_random_uuid()::text, '-', '') || replace(gen_random_uuid()::text, '-', '')
		WHERE id = 1
	`
	if _, err := s.db.Exec(query); err != nil {
		return fmt.Errorf(`store: unable to regenerate favorites feed token: %v`, err)
	}
	return nil
}
