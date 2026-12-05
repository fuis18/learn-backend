// Package unit implements the unit catalog: model, repository (pgx/SQL),
// service (business rules) and handler (HTTP).
//
// Units are reference data used by inventory and recipe ingredients. Their
// base_multiplier is relative to the base unit of their unit_type, so two
// units can only be converted when their unit_type matches. The primary
// unit of a type (is_primary) is the canonical unit ingredients are defined
// in; every other unit of the type is just another way to express it.
package unit

// Unit is one row of the unit catalog.
type Unit struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Abbreviation   string  `json:"abbreviation"`
	BaseMultiplier float64 `json:"baseMultiplier"`
	UnitType       string  `json:"unitType"`
	IsPrimary      bool    `json:"isPrimary"`
}

// UnitPatch is the body of PATCH /api/units/{id}: a pointer per field so an
// absent field can be told apart from a zero value.
type UnitPatch struct {
	Name           *string  `json:"name,omitempty"`
	Abbreviation   *string  `json:"abbreviation,omitempty"`
	BaseMultiplier *float64 `json:"baseMultiplier,omitempty"`
	UnitType       *string  `json:"unitType,omitempty"`
}
