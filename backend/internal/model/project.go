package model

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
)

// MaxSlugLength bounds a project or environment slug.
const MaxSlugLength = 64

// MaxDescriptionLength bounds a project description.
const MaxDescriptionLength = 256

var (
	// ErrSlugInvalid is returned for a slug that breaks the grammar below.
	ErrSlugInvalid = apierr.New("slug_invalid",
		"a slug is 1 to 64 lowercase letters, digits and hyphens, must not start or end with a hyphen, and must not be a UUID")
	// ErrNameEmpty is returned for a blank project or environment name.
	ErrNameEmpty = apierr.New("name_empty", "name must not be empty")
	// ErrNameTooLong is returned for a name over MaxNameLength.
	ErrNameTooLong = apierr.New("name_too_long", fmt.Sprintf("name must be at most %d characters", MaxNameLength)).
			With(map[string]any{"max": MaxNameLength})
	// ErrNameInvalid is returned for a name with control characters.
	ErrNameInvalid = apierr.New("name_invalid", "name must be printable text")
	// ErrDescriptionTooLong is returned for a description over MaxDescriptionLength.
	ErrDescriptionTooLong = apierr.New("description_too_long", fmt.Sprintf("description must be at most %d characters", MaxDescriptionLength)).
				With(map[string]any{"max": MaxDescriptionLength})
	// ErrConfirmationMismatch is returned when a destructive request does not
	// repeat the name of what it would destroy. It lives here because more
	// than one package asks for that confirmation: a project's slug, a
	// person's address.
	ErrConfirmationMismatch = apierr.New("confirmation_mismatch", "the confirmation does not match")
)

// Project is the unit of sharing: it owns environments, and through them
// every secret. Nothing in one project is visible from another.
type Project struct {
	ID   uuid.UUID
	Name string
	// Slug is what a path segment names the project by; see ValidateSlug.
	Slug        string
	Description string
	CreatedBy   uuid.UUID
	// OrganizationID is the organization that owns the project, nil for an
	// instance-level one. Its policy binds everyone acting in the project.
	OrganizationID *uuid.UUID
	// SecretOverwrite is what a write that adds a key does when the key is
	// already there.
	SecretOverwrite SecretOverwrite
	// Color is the project's chip in the UI, one of ProjectColors.
	Color ProjectColor
	// DeletedAt is set by a soft delete, which frees the slug.
	DeletedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SecretOverwrite is a project's answer to a write that adds a key which is
// already there. A write that does not say it adds is an upsert regardless.
type SecretOverwrite string

const (
	// OverwriteError refuses the write with secret_exists.
	OverwriteError SecretOverwrite = "error"
	// OverwriteWarn refuses it until it is repeated acknowledging the
	// finding, like a key check set to warn. It is the default.
	OverwriteWarn SecretOverwrite = "warn"
	// OverwriteSilently writes a new version as any other write would.
	OverwriteSilently SecretOverwrite = "overwrite"
)

// Valid reports whether o is one of the three answers.
func (o SecretOverwrite) Valid() bool {
	switch o {
	case OverwriteError, OverwriteWarn, OverwriteSilently:
		return true
	}
	return false
}

// ProjectColor is the colour a project is shown in. The server stores it so
// that every client shows a project the same way; a new project is given one
// at random unless the request names one.
type ProjectColor string

// The ten colours; a client maps each name to its own shade.
const (
	ColorRed    ProjectColor = "red"
	ColorOrange ProjectColor = "orange"
	ColorAmber  ProjectColor = "amber"
	ColorLime   ProjectColor = "lime"
	ColorGreen  ProjectColor = "green"
	ColorTeal   ProjectColor = "teal"
	ColorSky    ProjectColor = "sky"
	ColorBlue   ProjectColor = "blue"
	ColorViolet ProjectColor = "violet"
	ColorPink   ProjectColor = "pink"
)

// ProjectColors is every colour in the order a picker offers them. It must
// stay in step with the projects_color_value constraint.
var ProjectColors = []ProjectColor{
	ColorRed, ColorOrange, ColorAmber, ColorLime, ColorGreen,
	ColorTeal, ColorSky, ColorBlue, ColorViolet, ColorPink,
}

// Valid reports whether c is one of ProjectColors.
func (c ProjectColor) Valid() bool {
	switch c {
	case ColorRed, ColorOrange, ColorAmber, ColorLime, ColorGreen,
		ColorTeal, ColorSky, ColorBlue, ColorViolet, ColorPink:
		return true
	}
	return false
}

// Environment is a named partition of a project: the same keys, different
// values. Access rules are written against its slug.
type Environment struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
	Name      string
	Slug      string
	// Position orders the environment in the UI, 1-based and unique per
	// project among live rows.
	Position int
	// SecretDefault marks one of the environments a new secret is offered in.
	SecretDefault bool
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidateSlug checks a project or environment slug: 1 to MaxSlugLength
// lowercase letters, digits and hyphens, not starting or ending with a
// hyphen, and not parseable as a UUID, so a path segment is unambiguously a
// slug or an id. It is the same rule as the projects_slug_format and
// environments_slug_format constraints, and the two must stay in step.
func ValidateSlug(slug string) error {
	if slug == "" || len(slug) > MaxSlugLength {
		return ErrSlugInvalid
	}
	if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") {
		return ErrSlugInvalid
	}
	for _, r := range slug {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
		default:
			return ErrSlugInvalid
		}
	}
	if _, err := uuid.Parse(slug); err == nil {
		return ErrSlugInvalid
	}
	return nil
}

// SlugFrom suggests a slug for a name: lower case, every run of anything else
// a single hyphen, trimmed and cut to length. It can return a string
// ValidateSlug refuses (a name of punctuation alone yields ""), so the caller
// validates what it gets back.
func SlugFrom(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
		if b.Len() >= MaxSlugLength {
			break
		}
	}
	return b.String()
}

// NormalizeName trims and checks the display name of a project or an
// environment: non-empty, printable, at most MaxNameLength characters. It is
// user data in any script and is never translated.
func NormalizeName(name string) (string, error) {
	return normalizeName(name, ErrNameEmpty, ErrNameTooLong, ErrNameInvalid)
}

// NormalizeDescription trims a description and bounds its length, which is
// all the schema constrains: it is free text the UI renders and nothing
// turns into a variable name.
func NormalizeDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > MaxDescriptionLength {
		return "", ErrDescriptionTooLong
	}
	return description, nil
}

// ProjectRole is one custom role as it is stored. It belongs to one project,
// or to one organization, whose roles are usable in every project it owns;
// exactly one of ProjectID and OrganizationID is set.
type ProjectRole struct {
	ID             uuid.UUID
	ProjectID      *uuid.UUID
	OrganizationID *uuid.UUID
	Name           string
	Slug           string
	Description    string
	// Permissions is the raw document, exactly as it was written.
	Permissions []byte
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
