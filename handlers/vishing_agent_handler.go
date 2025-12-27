package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// VishingAgentsGet - List vishing agents
// NOTE: The router wiring and typed request/response structs for this handler
// will be generated from the OpenAPI spec. Until the openapi generator is run
// again, this method will be unused but kept ready for integration.
func (s *DefaultAPIService) VishingAgentsGet(ctx context.Context, limit int32, offset int32) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Defaults for pagination
	limitVal := int(limit)
	if limitVal <= 0 {
		limitVal = 50
	}
	offsetVal := int(offset)
	if offsetVal < 0 {
		offsetVal = 0
	}

	repo := db.NewVishingAgentRepository(s.DB)
	agents, total, err := repo.ListByTenantPaginated(tenantID, limitVal, offsetVal)
	if err != nil {
		logging.Errorf("VishingAgentsGet: failed to list agents: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to list vishing agents",
			Code:    http.StatusInternalServerError,
		}), nil
	}

	// Use a generic response map to avoid depending on not-yet-generated types.
	responseAgents := make([]map[string]interface{}, 0, len(agents))
	for _, agent := range agents {
		responseAgents = append(responseAgents, map[string]interface{}{
			"id":               agent.ID.String(),
			"tenantId":         agent.TenantID.String(),
			"agentName":        agent.AgentName,
			"agentDescription": agent.AgentDescription,
			"agentPrompt":      agent.AgentPrompt,
			"agentVariables":   []string(agent.AgentVariables),
			"language":         string(agent.Language),
			"createdAt":        agent.CreatedAt.Unix(),
			"updatedAt":        agent.UpdatedAt.Unix(),
		})
	}

	body := map[string]interface{}{
		"vishingAgents": responseAgents,
		"total":         total,
		"limit":         limitVal,
		"offset":        offsetVal,
	}

	return openapi.Response(http.StatusOK, body), nil
}

// VishingAgentsPost - Create vishing agent
func (s *DefaultAPIService) VishingAgentsPost(ctx context.Context, payload openapi.VishingAgentsGet200ResponseVishingAgentsInner) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	agent, err := mapTypedPayloadToVishingAgent(payload, tenantID, true)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	if err := agent.Validate(); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	repo := db.NewVishingAgentRepository(s.DB)
	if err := repo.Create(agent); err != nil {
		logging.Errorf("VishingAgentsPost: failed to create agent: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create vishing agent",
			Code:    http.StatusInternalServerError,
		}), nil
	}

	return openapi.Response(http.StatusCreated, mapVishingAgentToAPI(agent)), nil
}

// VishingAgentsIdGet - Get vishing agent
func (s *DefaultAPIService) VishingAgentsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}
	agentID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid vishing agent ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	repo := db.NewVishingAgentRepository(s.DB)
	agent, err := repo.GetByID(tenantID, agentID)
	if err != nil {
		logging.Errorf("VishingAgentsIdGet: failed to load agent: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load vishing agent",
			Code:    http.StatusInternalServerError,
		}), nil
	}
	if agent == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Vishing agent not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	return openapi.Response(http.StatusOK, mapVishingAgentToAPI(agent)), nil
}

// VishingAgentsIdPut - Update vishing agent
func (s *DefaultAPIService) VishingAgentsIdPut(ctx context.Context, id string, payload openapi.VishingAgentsGet200ResponseVishingAgentsInner) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}
	agentID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid vishing agent ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	repo := db.NewVishingAgentRepository(s.DB)
	existing, err := repo.GetByID(tenantID, agentID)
	if err != nil {
		logging.Errorf("VishingAgentsIdPut: failed to load agent: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load vishing agent",
			Code:    http.StatusInternalServerError,
		}), nil
	}
	if existing == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Vishing agent not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	agent, err := mapTypedPayloadToVishingAgent(payload, tenantID, false)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}
	agent.ID = existing.ID
	agent.CreatedAt = existing.CreatedAt

	if err := agent.Validate(); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	if err := repo.Update(agent); err != nil {
		logging.Errorf("VishingAgentsIdPut: failed to update agent: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update vishing agent",
			Code:    http.StatusInternalServerError,
		}), nil
	}

	return openapi.Response(http.StatusOK, mapVishingAgentToAPI(agent)), nil
}

// VishingAgentsIdDelete - Delete vishing agent
func (s *DefaultAPIService) VishingAgentsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}
	agentID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid vishing agent ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	repo := db.NewVishingAgentRepository(s.DB)
	if err := repo.Delete(tenantID, agentID); err != nil {
		logging.Errorf("VishingAgentsIdDelete: failed to delete agent: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to delete vishing agent",
			Code:    http.StatusInternalServerError,
		}), nil
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}

func mapPayloadToVishingAgent(payload map[string]interface{}, tenantID uuid.UUID, isCreate bool) (*models.VishingAgent, error) {
	agent := &models.VishingAgent{
		TenantID:       tenantID,
		AgentVariables: models.StringArray{},
		Language:       models.VishingLanguageEN,
	}

	if v, ok := payload["agentName"].(string); ok && v != "" {
		agent.AgentName = v
	}
	if v, ok := payload["agentDescription"].(string); ok && v != "" {
		desc := v
		agent.AgentDescription = &desc
	}
	if v, ok := payload["agentPrompt"].(string); ok && v != "" {
		agent.AgentPrompt = v
	}
	if vars, ok := payload["agentVariables"].([]interface{}); ok {
		for _, raw := range vars {
			if s, ok := raw.(string); ok && s != "" {
				agent.AgentVariables = append(agent.AgentVariables, s)
			}
		}
	}
	if lang, ok := payload["language"].(string); ok && lang != "" {
		agent.Language = models.VishingLanguage(lang)
	}

	return agent, nil
}

func mapTypedPayloadToVishingAgent(payload openapi.VishingAgentsGet200ResponseVishingAgentsInner, tenantID uuid.UUID, isCreate bool) (*models.VishingAgent, error) {
	agent := &models.VishingAgent{
		TenantID:       tenantID,
		AgentVariables: models.StringArray{},
		Language:       models.VishingLanguageEN,
	}

	agent.AgentName = payload.AgentName
	agent.AgentPrompt = payload.AgentPrompt

	// Handle optional agentDescription field - check if it's a pointer first
	if descPtr, ok := interface{}(payload.AgentDescription).(*string); ok && descPtr != nil && *descPtr != "" {
		agent.AgentDescription = descPtr
	} else if descStr, ok := interface{}(payload.AgentDescription).(string); ok && descStr != "" {
		agent.AgentDescription = &descStr
	}

	// Handle optional language field - check if it's a pointer first
	if langPtr, ok := interface{}(payload.Language).(*string); ok && langPtr != nil && *langPtr != "" {
		agent.Language = models.VishingLanguage(*langPtr)
	} else if langStr, ok := interface{}(payload.Language).(string); ok && langStr != "" {
		agent.Language = models.VishingLanguage(langStr)
	}

	// Handle agentVariables array
	if payload.AgentVariables != nil {
		agent.AgentVariables = models.StringArray(payload.AgentVariables)
	}

	return agent, nil
}

func mapVishingAgentToAPI(agent *models.VishingAgent) map[string]interface{} {
	if agent == nil {
		return nil
	}
	return map[string]interface{}{
		"id":               agent.ID.String(),
		"tenantId":         agent.TenantID.String(),
		"agentName":        agent.AgentName,
		"agentDescription": agent.AgentDescription,
		"agentPrompt":      agent.AgentPrompt,
		"agentVariables":   []string(agent.AgentVariables),
		"language":         string(agent.Language),
		"createdAt":        agent.CreatedAt.Unix(),
		"updatedAt":        agent.UpdatedAt.Unix(),
	}
}


