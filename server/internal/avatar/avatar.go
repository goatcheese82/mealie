// Package avatar keeps the picture of each user. The picture is one small
// WebP file in the database.
package avatar

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// ErrNotFound means that the user has no picture, or is not in the group.
var ErrNotFound = errors.New("avatar: not found")

// Converter makes the stored picture from an upload. media.Store is one.
type Converter interface {
	Avatar(ctx context.Context, src io.Reader) ([]byte, error)
}

// Image is the picture of a user.
type Image struct {
	Data []byte
	// Version changes when the picture changes.
	Version   string
	UpdatedAt time.Time
}

// Service keeps the pictures.
type Service struct {
	q      *store.Queries
	images Converter
	now    func() time.Time
}

// New returns a Service.
func New(pool *pgxpool.Pool, images Converter) *Service {
	return &Service{q: store.New(pool), images: images, now: time.Now}
}

// Set makes the picture of a user from an upload, in place of the picture
// that the user had. It returns the new version.
func (s *Service) Set(ctx context.Context, userID uuid.UUID, src io.Reader) (string, error) {
	data, err := s.images.Avatar(ctx, src)
	if err != nil {
		return "", err
	}
	version := strconv.FormatInt(s.now().UnixMilli(), 36)
	if err := s.q.SetUserImage(ctx, store.SetUserImageParams{UserID: userID, Data: data, Version: version}); err != nil {
		return "", err
	}
	return version, nil
}

// Delete removes the picture of a user. A user without a picture stays as it is.
func (s *Service) Delete(ctx context.Context, userID uuid.UUID) error {
	_, err := s.q.DeleteUserImage(ctx, userID)
	return err
}

// Version returns the version of the picture of a user, or nil when the
// user has no picture.
func (s *Service) Version(ctx context.Context, userID uuid.UUID) (*string, error) {
	version, err := s.q.GetUserImageVersion(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &version, nil
}

// Get returns the picture of a user of the group.
func (s *Service) Get(ctx context.Context, groupID, userID uuid.UUID) (Image, error) {
	row, err := s.q.GetUserImage(ctx, store.GetUserImageParams{UserID: userID, GroupID: groupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	if err != nil {
		return Image{}, err
	}
	return Image{Data: row.Data, Version: row.Version, UpdatedAt: row.UpdatedAt}, nil
}
