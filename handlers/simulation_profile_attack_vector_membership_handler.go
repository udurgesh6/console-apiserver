package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SimulationProfileAttackVectorMembershipsGet - List simulation profile attack vector memberships
func (s *DefaultAPIService) SimulationProfileAttackVectorMembershipsGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	memberships, err := repo.List(tenantUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to list memberships",
			Code:    http.StatusInternalServerError,
		}), err
	}

	response := make([]openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner, 0, len(memberships))
	for i := range memberships {
		response = append(response, mapMembershipToAPI(&memberships[i]))
	}

	return openapi.Response(http.StatusOK, response), nil
}

// SimulationProfileAttackVectorMembershipsPost - Create simulation profile attack vector membership
func (s *DefaultAPIService) SimulationProfileAttackVectorMembershipsPost(ctx context.Context, payload openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membership, err := s.buildMembershipModelFromPayload(&payload, tenantUUID, true)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	if resp, err := s.ensureMembershipReferencesExist(tenantUUID, membership); resp != nil || err != nil {
		if err != nil {
			return *resp, err
		}
		return *resp, nil
	}

	repo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	exists, err := repo.Exists(tenantUUID, membership.SimulationProfileID, membership.AttackVectorID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to check membership",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if exists {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Membership already exists for this simulation profile",
			Code:    http.StatusBadRequest,
		}), nil
	}

	if err := repo.Create(membership); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create membership",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusCreated, mapMembershipToAPI(membership)), nil
}

// SimulationProfileAttackVectorMembershipsIdGet - Get simulation profile attack vector membership
func (s *DefaultAPIService) SimulationProfileAttackVectorMembershipsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membershipID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid membership ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	membership, err := repo.GetByID(tenantUUID, membershipID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load membership",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if membership == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Membership not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	return openapi.Response(http.StatusOK, mapMembershipToAPI(membership)), nil
}

// SimulationProfileAttackVectorMembershipsIdPut - Update simulation profile attack vector membership
func (s *DefaultAPIService) SimulationProfileAttackVectorMembershipsIdPut(ctx context.Context, id string, payload openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membershipID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid membership ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	existing, err := repo.GetByID(tenantUUID, membershipID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load membership",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if existing == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Membership not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	membership, err := s.buildMembershipModelFromPayload(&payload, tenantUUID, false)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}
	membership.ID = existing.ID
	membership.CreatedAt = existing.CreatedAt
	if membership.UpdatedAt.IsZero() {
		membership.UpdatedAt = time.Now().UTC()
	}

	if resp, err := s.ensureMembershipReferencesExist(tenantUUID, membership); resp != nil || err != nil {
		if err != nil {
			return *resp, err
		}
		return *resp, nil
	}

	if err := repo.Update(membership); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update membership",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusOK, mapMembershipToAPI(membership)), nil
}

// SimulationProfileAttackVectorMembershipsIdDelete - Delete simulation profile attack vector membership
func (s *DefaultAPIService) SimulationProfileAttackVectorMembershipsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membershipID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid membership ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	if err := repo.Delete(tenantUUID, membershipID); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to delete membership",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}

func (s *DefaultAPIService) buildMembershipModelFromPayload(payload *openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner, tenant uuid.UUID, isCreate bool) (*models.SimulationProfileAttackVectorMembership, error) {
	if payload.SimulationProfileId == "" || payload.AttackVectorId == "" {
		return nil, errors.New("simulation profile and attack vector IDs are required")
	}

	profileID, err := uuid.Parse(payload.SimulationProfileId)
	if err != nil {
		return nil, err
	}
	vectorID, err := uuid.Parse(payload.AttackVectorId)
	if err != nil {
		return nil, err
	}

	isActive := payload.IsActive
	if isCreate && !payload.IsActive {
		isActive = true
	}

	membership := &models.SimulationProfileAttackVectorMembership{
		TenantID:            tenant,
		SimulationProfileID: profileID,
		AttackVectorID:      vectorID,
		IsActive:            isActive,
	}

	if !isCreate && payload.Id != "" {
		id, err := uuid.Parse(payload.Id)
		if err != nil {
			return nil, err
		}
		membership.ID = id
	}

	if payload.CreatedAt != 0 {
		membership.CreatedAt = time.Unix(payload.CreatedAt, 0).UTC()
	}
	if payload.UpdatedAt != 0 {
		membership.UpdatedAt = time.Unix(payload.UpdatedAt, 0).UTC()
	}

	return membership, nil
}

func (s *DefaultAPIService) ensureMembershipReferencesExist(tenant uuid.UUID, membership *models.SimulationProfileAttackVectorMembership) (*openapi.ImplResponse, error) {
	tenantStr := tenant.String()

	// Ensure simulation profile exists
	_, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantStr, map[string]interface{}{
		"id": membership.SimulationProfileID.String(),
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			resp := openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Simulation profile not found",
				Code:    http.StatusBadRequest,
			})
			return &resp, nil
		}
		resp := openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load simulation profile",
			Code:    http.StatusInternalServerError,
		})
		return &resp, err
	}

	// Ensure attack vector exists
	attackVectorRepo := db.NewAttackVectorRepository(s.DB)
	vector, err := attackVectorRepo.GetByID(tenant, membership.AttackVectorID)
	if err != nil {
		resp := openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load attack vector",
			Code:    http.StatusInternalServerError,
		})
		return &resp, err
	}
	if vector == nil {
		resp := openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Attack vector not found",
			Code:    http.StatusBadRequest,
		})
		return &resp, nil
	}

	return nil, nil
}

func mapMembershipToAPI(membership *models.SimulationProfileAttackVectorMembership) openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner {
	resp := openapi.SimulationProfileAttackVectorMembershipsGet200ResponseInner{
		Id:                  membership.ID.String(),
		SimulationProfileId: membership.SimulationProfileID.String(),
		AttackVectorId:      membership.AttackVectorID.String(),
		TenantId:            membership.TenantID.String(),
		IsActive:            membership.IsActive,
		CreatedAt:           membership.CreatedAt.Unix(),
		UpdatedAt:           membership.UpdatedAt.Unix(),
	}
	return resp
}

