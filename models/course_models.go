package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Course represents a course in the database
type Course struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	Name        string         `gorm:"not null" json:"name"`
	Description string         `json:"description"`
	CategoryID  uuid.UUID      `gorm:"type:uuid;not null" json:"category_id"`
	CreatedBy   uuid.UUID      `gorm:"type:uuid;not null" json:"created_by"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Category Category  `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Creator  User      `gorm:"foreignKey:CreatedBy" json:"creator,omitempty"`
	Episodes []Episode `gorm:"foreignKey:CourseID" json:"episodes,omitempty"`
}

// Episode represents an episode within a course
type Episode struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	CourseID    uuid.UUID      `gorm:"type:uuid;not null" json:"course_id"`
	Title       string         `gorm:"not null" json:"title"`
	Description string         `json:"description"`
	Duration    int            `gorm:"not null" json:"duration"` // in minutes
	Order       int            `gorm:"not null" json:"order"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Course Course `gorm:"foreignKey:CourseID" json:"course,omitempty"`
}

// Category represents a course category
type Category struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	Name        string         `gorm:"not null" json:"name"`
	Description string         `json:"description"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Courses []Course `gorm:"foreignKey:CategoryID" json:"courses,omitempty"`
}

// User represents a user (placeholder - should match your existing User model)
type User struct {
	ID        uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	Email     string    `gorm:"uniqueIndex;not null" json:"email"`
	FirstName string    `gorm:"not null" json:"first_name"`
	LastName  string    `gorm:"not null" json:"last_name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Request/Response models for service layer

// CourseCreateRequest represents the data needed to create a course
type CourseCreateRequest struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	CategoryID  uuid.UUID                 `json:"category_id"`
	Episodes    []EpisodeCreateRequest    `json:"episodes"`
}

// EpisodeCreateRequest represents the data needed to create an episode
type EpisodeCreateRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Duration    int    `json:"duration"` // in minutes
	Order       int    `json:"order"`
}

// CategoryCreateRequest represents the data needed to create a category
type CategoryCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
