package recipes

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// MaxAssets is the number of assets one recipe can have.
const MaxAssets = 50

// ErrTooManyAssets says that the recipe has MaxAssets assets.
var ErrTooManyAssets = errors.New("recipes: the recipe has too many assets")

// editable returns a recipe of the actor's group that the actor can edit.
func (s *Service) editable(ctx context.Context, a Actor, id uuid.UUID) (store.Recipe, error) {
	r, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: id, GroupID: a.GroupID})
	if err != nil {
		return store.Recipe{}, mapErr(err)
	}
	ok, err := canEdit(ctx, s.q, a, r)
	if err != nil {
		return store.Recipe{}, err
	}
	if !ok {
		return store.Recipe{}, ErrForbidden
	}
	return r, nil
}

// SetImage stores an uploaded image as the recipe's image and returns
// the new image version.
func (s *Service) SetImage(ctx context.Context, a Actor, id uuid.UUID, src io.Reader) (string, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return "", err
	}
	if err := s.media.SaveImage(ctx, r.ID, src); err != nil {
		return "", err
	}
	version := strconv.FormatInt(time.Now().UnixMilli(), 36)
	if _, err := s.q.SetRecipeImageVersion(ctx, store.SetRecipeImageVersionParams{ImageVersion: &version, ID: r.ID, GroupID: r.GroupID}); err != nil {
		return "", mapErr(err)
	}
	return version, nil
}

// DeleteImage removes the recipe's image. A recipe without an image stays as it is.
func (s *Service) DeleteImage(ctx context.Context, a Actor, id uuid.UUID) error {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return err
	}
	if r.ImageVersion == nil {
		return nil
	}
	if _, err := s.q.SetRecipeImageVersion(ctx, store.SetRecipeImageVersionParams{ID: r.ID, GroupID: r.GroupID}); err != nil {
		return mapErr(err)
	}
	if err := s.media.DeleteImage(r.ID); err != nil {
		s.log.ErrorContext(ctx, "delete recipe image files", "recipe", r.ID, "error", err)
	}
	return nil
}

// File is a stored file that is ready to send.
type File struct {
	*os.File
	ModTime time.Time
	// Version changes when the content changes.
	Version string
}

func open(filePath, version string) (File, error) {
	f, err := os.Open(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return File{}, err
	}
	return File{File: f, ModTime: info.ModTime(), Version: version}, nil
}

// Image opens one size of the image of a recipe in the actor's group.
// The caller closes the file.
func (s *Service) Image(ctx context.Context, a Actor, id uuid.UUID, size media.Size) (File, error) {
	r, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: id, GroupID: a.GroupID})
	if err != nil {
		return File{}, mapErr(err)
	}
	if r.ImageVersion == nil {
		return File{}, ErrNotFound
	}
	return open(s.media.ImagePath(r.ID, size), *r.ImageVersion)
}

// AddAsset attaches a file to a recipe. name is what people see. An
// empty name becomes the file name without its extension.
func (s *Service) AddAsset(ctx context.Context, a Actor, id uuid.UUID, name, fileName string, src io.Reader) (store.RecipeAsset, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return store.RecipeAsset{}, err
	}
	count, err := s.q.CountRecipeAssets(ctx, r.ID)
	if err != nil {
		return store.RecipeAsset{}, err
	}
	if count >= MaxAssets {
		return store.RecipeAsset{}, ErrTooManyAssets
	}
	fileName = media.CleanFileName(fileName)
	if name = strings.TrimSpace(name); name == "" {
		name = strings.TrimSuffix(fileName, path.Ext(fileName))
	}
	assetID := uuid.Must(uuid.NewV7())
	size, err := s.media.SaveAsset(r.ID, assetID, src)
	if err != nil {
		return store.RecipeAsset{}, err
	}
	asset, err := s.q.CreateRecipeAsset(ctx, store.CreateRecipeAssetParams{
		ID: assetID, RecipeID: r.ID, Name: name, FileName: fileName, SizeBytes: size,
	})
	if err != nil {
		// Without its row, nothing would ever delete the file.
		if derr := s.media.DeleteAsset(r.ID, assetID); derr != nil {
			s.log.ErrorContext(ctx, "delete asset file", "recipe", r.ID, "asset", assetID, "error", derr)
		}
		return store.RecipeAsset{}, mapErr(err)
	}
	return asset, nil
}

// DeleteAsset removes an asset from a recipe.
func (s *Service) DeleteAsset(ctx context.Context, a Actor, id, assetID uuid.UUID) error {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return err
	}
	n, err := s.q.DeleteRecipeAsset(ctx, store.DeleteRecipeAssetParams{ID: assetID, RecipeID: r.ID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := s.media.DeleteAsset(r.ID, assetID); err != nil {
		s.log.ErrorContext(ctx, "delete asset file", "recipe", r.ID, "asset", assetID, "error", err)
	}
	return nil
}

// Asset opens the file of an asset of a recipe in the actor's group.
// The caller closes the file.
func (s *Service) Asset(ctx context.Context, a Actor, id, assetID uuid.UUID) (store.RecipeAsset, File, error) {
	r, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: id, GroupID: a.GroupID})
	if err != nil {
		return store.RecipeAsset{}, File{}, mapErr(err)
	}
	asset, err := s.q.GetRecipeAsset(ctx, store.GetRecipeAssetParams{ID: assetID, RecipeID: r.ID})
	if err != nil {
		return store.RecipeAsset{}, File{}, mapErr(err)
	}
	f, err := open(s.media.AssetPath(r.ID, asset.ID), asset.ID.String())
	return asset, f, err
}
