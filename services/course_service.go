package services

import (
	"context"
	"errors"
	"fmt"

	"phishsheriff/common/db"
	"phishsheriff/common/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CourseService struct {
	db *gorm.DB
}

func NewCourseService(db *gorm.DB) *CourseService {
	return &CourseService{db: db}
}

// Request/Response models for service layer

// CourseCreateRequest represents the data needed to create a course
type CourseCreateRequest struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Category    string                 `json:"category"`
	Episodes    []EpisodeCreateRequest `json:"episodes"`
}

// VideoUrlRequest represents a video URL request
type VideoUrlRequest struct {
	Language string `json:"language"`
	URL      string `json:"url"`
}

// SubtitleUrlRequest represents a subtitle URL request
type SubtitleUrlRequest struct {
	Language string `json:"language"`
	URL      string `json:"url"`
}

// EpisodeCreateRequest represents the data needed to create an episode
type EpisodeCreateRequest struct {
	Title       string               `json:"title"`
	Description string               `json:"description"`
	Order       int                  `json:"order"`
	Video       []VideoUrlRequest    `json:"video"`
	Subtitle    []SubtitleUrlRequest `json:"subtitle"`
}

// CategoryCreateRequest represents the data needed to create a category
type CategoryCreateRequest struct {
	TenantID     string                `json:"tenant_id"`
	CategoryType models.CategoryType   `json:"category_type"`
	Name         string                `json:"name"`
	Description  string                `json:"description"`
}

// CreateCourse creates a new course with episodes
func (s *CourseService) CreateCourse(ctx context.Context, courseData CourseCreateRequest) (*models.Course, error) {
	// Start a transaction
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Create the course using DAO
	course := &models.Course{
		Name:        courseData.Name,
		Description: courseData.Description,
	}

	if err := db.GetCourseDao().Create(tx, course); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Prepare episodes for batch creation
	var episodes []models.Episode
	for i, episodeData := range courseData.Episodes {
		order := episodeData.Order
		// If order is not specified, use the index
		if order == 0 {
			order = i + 1
		}

		// Map request video/subtitle to VideoUrlList and SubtitleUrlList
		var videos models.VideoUrlList
		for _, v := range episodeData.Video {
			videos = append(videos, models.VideoUrl{Language: v.Language, URL: v.URL})
		}
		var subtitles models.SubtitleUrlList
		for _, srt := range episodeData.Subtitle {
			subtitles = append(subtitles, models.SubtitleUrl{Language: srt.Language, URL: srt.URL})
		}

		episode := models.Episode{
			CourseID:    course.ID,
			Title:       episodeData.Title,
			Description: episodeData.Description,
			Order:       order,
			Video:       videos,
			Subtitle:    subtitles,
		}

		episodes = append(episodes, episode)
	}

	// Create episodes using DAO batch method
	if err := db.GetEpisodeDao().CreateBatch(tx, episodes); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	// Load the course with relationships using DAO
	return db.GetCourseDao().GetByID(s.db, course.ID)
}

// GetCourse retrieves a course by ID
func (s *CourseService) GetCourse(ctx context.Context, courseID uuid.UUID) (*models.Course, error) {
	return db.GetCourseDao().GetByID(s.db, courseID)
}

// GetCourses retrieves courses with optional filtering
func (s *CourseService) GetCourses(ctx context.Context, category *string, limit, offset int) ([]models.Course, int64, error) {
	return s.GetCoursesWithQueryAndSort(ctx, category, limit, offset, "", "name", "asc")
}

// GetCoursesWithQueryAndSort retrieves courses with query filtering and sorting
func (s *CourseService) GetCoursesWithQueryAndSort(ctx context.Context, category *string, limit, offset int, nameQuery, sortKey, sortDirection string) ([]models.Course, int64, error) {
	return db.GetCourseDao().GetAllWithQueryAndSort(s.db, category, limit, offset, nameQuery, sortKey, sortDirection)
}

// QueryCoursesByCategories retrieves courses filtered by multiple category names
func (s *CourseService) QueryCoursesByCategories(ctx context.Context, categories []*string) ([]models.Course, int64, error) {
	if len(categories) == 0 {
		// If no categories provided, return all courses
		return db.GetCourseDao().GetAll(s.db, nil, 1000, 0)
	}

	// Query courses by multiple category names
	return db.GetCourseDao().GetByCategories(s.db, categories)
}

// UpdateCourse updates an existing course
func (s *CourseService) UpdateCourse(ctx context.Context, courseID uuid.UUID, courseData CourseCreateRequest) (*models.Course, error) {
	// Start a transaction
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Check if course exists and get it
	course, err := db.GetCourseDao().GetByID(tx, courseID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	// Update course fields
	course.Name = courseData.Name
	course.Description = courseData.Description

	if err := db.GetCourseDao().Update(tx, course); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Delete existing episodes using DAO
	if err := db.GetEpisodeDao().DeleteByCourseID(tx, courseID); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Prepare new episodes for batch creation
	var episodes []models.Episode
	for i, episodeData := range courseData.Episodes {
		order := episodeData.Order
		// If order is not specified, use the index
		if order == 0 {
			order = i + 1
		}

		var videos models.VideoUrlList
		for _, v := range episodeData.Video {
			videos = append(videos, models.VideoUrl{Language: v.Language, URL: v.URL})
		}
		var subtitles models.SubtitleUrlList
		for _, srt := range episodeData.Subtitle {
			subtitles = append(subtitles, models.SubtitleUrl{Language: srt.Language, URL: srt.URL})
		}

		episode := models.Episode{
			CourseID:    course.ID,
			Title:       episodeData.Title,
			Description: episodeData.Description,
			Order:       order,
			Video:       videos,
			Subtitle:    subtitles,
		}

		episodes = append(episodes, episode)
	}

	// Create new episodes using DAO batch method
	if err := db.GetEpisodeDao().CreateBatch(tx, episodes); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Commit the transaction
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	// Load the course with relationships using DAO
	return db.GetCourseDao().GetByID(s.db, course.ID)
}

// DeleteCourse deletes a course and all its episodes
func (s *CourseService) DeleteCourse(ctx context.Context, courseID uuid.UUID) error {
	return db.GetCourseDao().Delete(s.db, courseID)
}

// CreateCategory creates a new category
func (s *CourseService) CreateCategory(ctx context.Context, categoryData CategoryCreateRequest) (*models.Category, error) {
	tenantID, err := uuid.Parse(categoryData.TenantID)
	if err != nil {
		return nil, fmt.Errorf("invalid tenant ID: %w", err)
	}

	desc := categoryData.Description
	category := &models.Category{
		TenantID:     tenantID,
		CategoryType: categoryData.CategoryType,
		Name:         categoryData.Name,
		Description:  &desc,
		IsActive:     true,
	}

	// Validate category
	if err := category.Validate(); err != nil {
		return nil, err
	}

	repo := db.NewCategoryRepository(s.db)
	if err := repo.Create(category); err != nil {
		return nil, err
	}

	return category, nil
}

// GetCategory retrieves a category by ID
func (s *CourseService) GetCategory(ctx context.Context, categoryID uuid.UUID) (*models.Category, error) {
	return db.GetCategoryDao().GetByID(s.db, categoryID)
}

// GetCategories retrieves all categories for a tenant, optionally filtered by category type
func (s *CourseService) GetCategories(ctx context.Context, tenantID uuid.UUID, categoryType *models.CategoryType) ([]models.Category, error) {
	repo := db.NewCategoryRepository(s.db)
	if categoryType != nil {
		return repo.GetByType(tenantID, *categoryType)
	}
	return repo.GetByTenant(tenantID)
}

// UpdateCategory updates an existing category
func (s *CourseService) UpdateCategory(ctx context.Context, categoryID uuid.UUID, categoryData CategoryCreateRequest) (*models.Category, error) {
	repo := db.NewCategoryRepository(s.db)
	
	// Get existing category
	category, err := repo.GetByID(categoryID)
	if err != nil {
		return nil, err
	}
	if category == nil {
		return nil, errors.New("category not found")
	}

	// Update fields
	category.Name = categoryData.Name
	desc := categoryData.Description
	category.Description = &desc
	if categoryData.CategoryType != "" {
		category.CategoryType = categoryData.CategoryType
	}

	// Validate category
	if err := category.Validate(); err != nil {
		return nil, err
	}

	// Save using repository
	if err := repo.Update(category); err != nil {
		return nil, err
	}

	return category, nil
}

// DeleteCategory deletes a category
func (s *CourseService) DeleteCategory(ctx context.Context, categoryID uuid.UUID) error {
	return db.GetCategoryDao().Delete(s.db, categoryID)
}

// GetCoursesByCategory retrieves courses by category name
func (s *CourseService) GetCoursesByCategory(ctx context.Context, category string) ([]models.Course, error) {
	return db.GetCourseDao().GetByCategory(s.db, category)
}

// GetEpisodesByCourse retrieves episodes by course ID
func (s *CourseService) GetEpisodesByCourse(ctx context.Context, courseID uuid.UUID) ([]models.Episode, error) {
	return db.GetEpisodeDao().GetByCourseID(s.db, courseID)
}

// CategoryExists checks if a category exists
func (s *CourseService) CategoryExists(ctx context.Context, categoryID uuid.UUID) (bool, error) {
	return db.GetCategoryDao().Exists(s.db, categoryID)
}

// GetCoursesByIDs retrieves courses by a list of IDs
func (s *CourseService) GetCoursesByIDs(ctx context.Context, courseIDs []uuid.UUID) ([]models.Course, error) {
	if len(courseIDs) == 0 {
		return []models.Course{}, nil
	}

	var courses []models.Course
	err := s.db.Preload("Episodes").Where("id IN ?", courseIDs).Find(&courses).Error
	if err != nil {
		return nil, err
	}

	return courses, nil
}
