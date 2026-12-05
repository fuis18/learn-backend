package ingredient

import (
        "context"
        "log/slog"
        "strings"
        "unicode/utf8"

        "cache-aside/internal/platform/apperr"
        "cache-aside/internal/platform/logger"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake.
type repository interface {
        List(ctx context.Context, f ListFilter) ([]Ingredient, error)
        Get(ctx context.Context, id int) (Ingredient, error)
        NameTaken(ctx context.Context, name string, excludeID *int) (bool, error)
        Unit(ctx context.Context, id int) (UnitRef, error)
        IncompatibleUnit(ctx context.Context, ingredientID, unitID int) (bool, error)
        Create(ctx context.Context, in IngredientInput) (Ingredient, error)
        Update(ctx context.Context, id int, patch IngredientPatch) (Ingredient, error)
        Delete(ctx context.Context, id int) error
}

// Service owns the ingredient rules: normalization, unit validation and the
// guard that prevents changing the unit type of an ingredient already used by
// inventory or a recipe.
type Service struct {
        repo repository
}

// NewService wires the service to its repository.
func NewService(repo repository) *Service {
        return &Service{repo: repo}
}

// List returns the ingredients matching f: with an empty filter it is the
// whole catalog, with Like set it is the ingredients whose name contains it.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Ingredient, error) {
        return s.repo.List(ctx, f)
}

// Get returns one ingredient with its derived price.
func (s *Service) Get(ctx context.Context, id int) (Ingredient, error) {
        return s.repo.Get(ctx, id)
}

// Create validates the payload and persists the ingredient.
func (s *Service) Create(ctx context.Context, in IngredientInput) (Ingredient, error) {
        in.Name = strings.TrimSpace(in.Name)
        if msg := validateBasics(in.Name, in.UnitID); msg != "" {
                return Ingredient{}, apperr.Invalid(msg)
        }
        if err := s.ensurePrimaryUnit(ctx, in.UnitID); err != nil {
                return Ingredient{}, err
        }

        taken, err := s.repo.NameTaken(ctx, in.Name, nil)
        if err != nil {
                return Ingredient{}, err
        }
        if taken {
                return Ingredient{}, apperr.Conflict("name already exists")
        }

        created, err := s.repo.Create(ctx, in)
        if err != nil {
                return Ingredient{}, err
        }

        logger.From(ctx).Info("ingredient created",
                slog.Int("id", created.ID),
                slog.String("name", created.Name),
                slog.Int("unit_id", created.UnitID),
        )
        return created, nil
}

// Update validates each field present in the patch and applies it.
func (s *Service) Update(ctx context.Context, id int, patch IngredientPatch) (Ingredient, error) {
        if patch.Name != nil {
                trimmed := strings.TrimSpace(*patch.Name)
                if msg := validateBasics(trimmed, 1); msg != "" {
                        return Ingredient{}, apperr.Invalid(msg)
                }
                patch.Name = &trimmed

                taken, err := s.repo.NameTaken(ctx, trimmed, &id)
                if err != nil {
                        return Ingredient{}, err
                }
                if taken {
                        return Ingredient{}, apperr.Conflict("name already exists")
                }
        }
        if patch.UnitID != nil {
                if *patch.UnitID <= 0 {
                        return Ingredient{}, apperr.Invalid("unitId must be a positive integer")
                }
                if err := s.ensurePrimaryUnit(ctx, *patch.UnitID); err != nil {
                        return Ingredient{}, err
                }
                incompatible, err := s.repo.IncompatibleUnit(ctx, id, *patch.UnitID)
                if err != nil {
                        return Ingredient{}, err
                }
                if incompatible {
                        return Ingredient{}, apperr.Conflict("unit type is incompatible with inventory or recipes that use this ingredient")
                }
        }
        if patch.Name == nil && patch.UnitID == nil {
                return Ingredient{}, apperr.Invalid("no fields to update (send name and/or unitId)")
        }

        updated, err := s.repo.Update(ctx, id, patch)
        if err != nil {
                return Ingredient{}, err
        }

        logger.From(ctx).Info("ingredient updated",
                slog.Int("id", updated.ID),
                slog.String("name", updated.Name),
                slog.Int("unit_id", updated.UnitID),
        )
        return updated, nil
}

// Delete removes an ingredient.
func (s *Service) Delete(ctx context.Context, id int) error {
        if err := s.repo.Delete(ctx, id); err != nil {
                return err
        }
        logger.From(ctx).Info("ingredient deleted", slog.Int("id", id))
        return nil
}

// ensurePrimaryUnit checks that the unit exists and is the primary unit of
// its type: an ingredient is the canonical item, so it is always measured in
// the base unit (g, ml, u...). Presentations and recipe lines can then use
// any other unit of the same type and convert through base_multiplier.
func (s *Service) ensurePrimaryUnit(ctx context.Context, id int) error {
        u, err := s.repo.Unit(ctx, id)
        if err == nil {
                if !u.IsPrimary {
                        return apperr.Invalid("unitId must be a primary unit (the base unit of its type)")
                }
                return nil
        }
        if apperr.KindOf(err) == apperr.KindNotFound {
                return apperr.Invalid("unit not found")
        }
        return err
}

func validateBasics(name string, unitID int) string {
        nameLen := utf8.RuneCountInString(name)
        if nameLen < 1 || nameLen > 80 {
                return "name must be between 1 and 80 characters"
        }
        if unitID <= 0 {
                return "unitId must be a positive integer"
        }
        return ""
}
