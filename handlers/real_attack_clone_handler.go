package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// RealAttackClonesGet - List real attack clones
func (s *DefaultAPIService) RealAttackClonesGet(ctx context.Context, limit int32, offset int32) (openapi.ImplResponse, error) {
	logging.Debugf("RealAttackClonesGet: Starting real attack clones retrieval")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("RealAttackClonesGet: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("RealAttackClonesGet: Authentication successful, tenantID: %s", tenantID)

	// Set defaults if not provided
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Debugf("RealAttackClonesGet: Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Get real attack clones from repository
	repo := db.NewRealAttackCloneRepository(s.DB)
	clones, total, err := repo.GetByTenantPaginated(tenantUUID, int(limit), int(offset))
	if err != nil {
		logging.Debugf("RealAttackClonesGet: Failed to retrieve real attack clones: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	logging.Debugf("RealAttackClonesGet: Retrieved %d real attack clones", len(clones))

	// Convert to OpenAPI format
	cloneDataList := make([]openapi.RealAttackClonesGet200ResponseClonesInner, 0, len(clones))
	for i := range clones {
		cloneData := openapi.RealAttackClonesGet200ResponseClonesInner{
			Id:            clones[i].ID.String(),
			TenantId:      clones[i].TenantID.String(),
			Subject:       clones[i].Subject,
			SenderEmail:   clones[i].SenderEmail,
			SanitizedHtml: clones[i].SanitizedHTML,
			CreatedAt:     clones[i].CreatedAt.Unix(),
			UpdatedAt:     clones[i].UpdatedAt.Unix(),
		}

		if clones[i].SenderDisplayName != nil {
			cloneData.SenderDisplayName = *clones[i].SenderDisplayName
		}
		if clones[i].OriginalHTML != nil {
			cloneData.OriginalHtml = *clones[i].OriginalHTML
		}
		if clones[i].MessageID != nil {
			cloneData.MessageId = *clones[i].MessageID
		}
		if clones[i].ReceivedAt != nil {
			cloneData.ReceivedAt = clones[i].ReceivedAt.Unix()
		}

		cloneDataList = append(cloneDataList, cloneData)
	}

	// Build paginated response
	resp := openapi.RealAttackClonesGet200Response{
		Clones: cloneDataList,
		Total:  int32(total),
		Limit:  limit,
		Offset: offset,
	}

	return openapi.Response(http.StatusOK, resp), nil
}

// RealAttackClonesIdDelete - Delete real attack clone by ID
func (s *DefaultAPIService) RealAttackClonesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	logging.Debugf("RealAttackClonesIdDelete: Starting deletion for ID: %s", id)
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("RealAttackClonesIdDelete: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("RealAttackClonesIdDelete: Authentication successful, tenantID: %s", tenantID)

	// Parse UUIDs
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Debugf("RealAttackClonesIdDelete: Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	cloneUUID, err := uuid.Parse(id)
	if err != nil {
		logging.Debugf("RealAttackClonesIdDelete: Invalid clone ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid clone ID",
			Code:    400,
		}), err
	}

	// Check if the real attack clone exists
	repo := db.NewRealAttackCloneRepository(s.DB)
	clone, err := repo.GetByID(tenantUUID, cloneUUID)
	if err != nil {
		logging.Debugf("RealAttackClonesIdDelete: Error checking clone existence: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if clone == nil {
		logging.Debugf("RealAttackClonesIdDelete: Clone not found: %s", id)
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Real attack clone not found",
			Code:    404,
		}), nil
	}
	logging.Debugf("RealAttackClonesIdDelete: Found clone to delete: %s", clone.Subject)

	// Delete the clone
	err = repo.Delete(tenantUUID, cloneUUID)
	if err != nil {
		logging.Debugf("RealAttackClonesIdDelete: Failed to delete clone: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	logging.Debugf("RealAttackClonesIdDelete: Successfully deleted clone: %s", id)
	return openapi.Response(http.StatusNoContent, nil), nil
}
