package handlers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ensureAttackVectorForTemplate returns the attack vector mapped to the given template,
// creating one if missing.
func (s *DefaultAPIService) ensureAttackVectorForTemplate(tenantID uuid.UUID, template *openapi.EmailTemplatesGet200ResponseTemplatesInner) (*models.AttackVector, error) {
	repo := db.NewAttackVectorRepository(s.DB)

	templateUUID, err := uuid.Parse(template.Id)
	if err != nil {
		return nil, fmt.Errorf("invalid template id: %w", err)
	}

	existing, err := repo.FindByEmailTemplateID(tenantID, templateUUID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	name := template.Name
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("Attack Vector %s", template.Id)
	}

	vector := &models.AttackVector{
		ID:              uuid.New(),
		TenantID:        tenantID,
		Name:            name,
		EmailTemplateID: &templateUUID,
		IsActive:        true,
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}

	if template.Description != "" {
		desc := template.Description
		vector.Description = &desc
	}

	if err := repo.Create(vector); err != nil {
		return nil, err
	}

	return vector, nil
}

func (s *DefaultAPIService) syncDefaultAttackVectorsForProfile(tenantUUID uuid.UUID, tenantID string, profileUUID uuid.UUID) error {
	systemTemplates, err := db.GetEmailTemplateDao().GetDataMany(s.DB, &utils.SuperAdminTenantId, nil)
	if err != nil {
		return err
	}

	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)

	for _, systemTemplate := range systemTemplates {
		userTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"systemTemplateId": systemTemplate.Id,
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}

		vector, err := s.ensureAttackVectorForTemplate(tenantUUID, userTemplate)
		if err != nil {
			return err
		}

		exists, err := membershipRepo.Exists(tenantUUID, profileUUID, vector.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		membership := &models.SimulationProfileAttackVectorMembership{
			TenantID:            tenantUUID,
			SimulationProfileID: profileUUID,
			AttackVectorID:      vector.ID,
			IsActive:            true,
			CreatedAt:           time.Now().UTC(),
			UpdatedAt:           time.Now().UTC(),
		}
		if err := membershipRepo.Create(membership); err != nil {
			return err
		}
	}

	return nil
}

func (s *DefaultAPIService) removeDefaultAttackVectorsFromProfile(tenantUUID uuid.UUID, tenantID string, profileUUID uuid.UUID) error {
	systemTemplates, err := db.GetEmailTemplateDao().GetDataMany(s.DB, &utils.SuperAdminTenantId, nil)
	if err != nil {
		return err
	}

	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	attackVectorRepo := db.NewAttackVectorRepository(s.DB)

	for _, systemTemplate := range systemTemplates {
		userTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"systemTemplateId": systemTemplate.Id,
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}

		templateUUID, err := uuid.Parse(userTemplate.Id)
		if err != nil {
			continue
		}

		vector, err := attackVectorRepo.FindByEmailTemplateID(tenantUUID, templateUUID)
		if err != nil {
			return err
		}
		if vector == nil {
			continue
		}

		if err := membershipRepo.DeleteByProfileAndVector(tenantUUID, profileUUID, vector.ID); err != nil {
			return err
		}
	}

	return nil
}
