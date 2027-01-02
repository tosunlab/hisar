package api

import (
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/server/internal/service"
	"github.com/tryhisar/hisar/server/internal/store"
)

// registerServiceAccountRoutes adds the routes people manage service accounts with, behind requireSession, and the
// routes service accounts read with, behind requireServiceAccountSession, which no other route accepts (docs/docs/security/service-accounts.md).
func (s *Server) registerServiceAccountRoutes(apiGroup fiber.Router) {
	apiGroup.Post("/service-accounts", s.requireSession, s.handleCreateServiceAccount)
	apiGroup.Get("/service-accounts", s.requireSession, s.handleListServiceAccounts)
	apiGroup.Delete("/service-accounts/:serviceAccount", s.requireSession, s.handleDeleteServiceAccount)
	apiGroup.Patch("/service-accounts/:serviceAccount", s.requireSession, s.handleUpdateServiceAccount)
	apiGroup.Put("/service-accounts/:serviceAccount/vaults/:vault", s.requireSession, s.handleGrantServiceAccountVault)
	apiGroup.Delete("/service-accounts/:serviceAccount/vaults/:vault", s.requireSession, s.handleRevokeServiceAccountVault)

	apiGroup.Post("/service-account/sign-in", s.limitServiceAccountRate, s.handleSignInServiceAccount)
	apiGroup.Post("/service-account/sign-out", s.requireServiceAccountSession, s.handleSignOutServiceAccount)
	apiGroup.Get("/service-account/vaults", s.limitServiceAccountRate, s.requireServiceAccountSession, s.handleListServiceAccountVaults)
	apiGroup.Get("/service-account/vaults/:vault/changes", s.requireServiceAccountSession, s.handleListServiceAccountChanges)
}

type serviceAccountSessionKey struct{}

func getServiceAccountSession(c fiber.Ctx) *service.ServiceAccountSession {
	return c.Locals(serviceAccountSessionKey{}).(*service.ServiceAccountSession)
}

func (s *Server) limitServiceAccountRate(c fiber.Ctx) error {
	if !s.serviceAccountLimiter.Allow(s.getClientIP(c)) {
		return createAPIError(fiber.StatusTooManyRequests, "too many requests")
	}
	return c.Next()
}

func (s *Server) requireServiceAccountSession(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return createAPIError(fiber.StatusUnauthorized, "unauthorized")
	}
	session, err := s.service.AuthenticateServiceAccount(c.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		return createAPIError(fiber.StatusUnauthorized, "unauthorized")
	}
	if err != nil {
		log.Printf("service account session lookup: %v", err)
		return service.ErrDatabaseUnavailable
	}
	c.Locals(serviceAccountSessionKey{}, session)
	return c.Next()
}

func (s *Server) handleCreateServiceAccount(c fiber.Ctx) error {
	var request apitypes.CreateServiceAccountRequest
	if err := decodeBody(c, &request); err != nil {
		return err
	}
	created, err := s.service.CreateServiceAccount(c.Context(), s.getActor(c), &request)
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(created)
}

func (s *Server) handleListServiceAccounts(c fiber.Ctx) error {
	accounts, err := s.service.ListServiceAccounts(c.Context(), s.getActor(c))
	if err != nil {
		return err
	}
	return c.JSON(accounts)
}

func (s *Server) handleDeleteServiceAccount(c fiber.Ctx) error {
	if err := s.service.DeleteServiceAccount(c.Context(), s.getActor(c), c.Params("serviceAccount")); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleUpdateServiceAccount(c fiber.Ctx) error {
	var request apitypes.UpdateServiceAccountRequest
	if err := decodeBody(c, &request); err != nil {
		return err
	}
	if err := s.service.RequireServiceAccountApproval(c.Context(), s.getActor(c), c.Params("serviceAccount"), &request); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleGrantServiceAccountVault(c fiber.Ctx) error {
	var request apitypes.GrantServiceAccountVaultRequest
	if err := decodeBody(c, &request); err != nil {
		return err
	}
	if err := s.service.GrantServiceAccountVault(c.Context(), s.getActor(c), c.Params("serviceAccount"), c.Params("vault"), &request); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleRevokeServiceAccountVault(c fiber.Ctx) error {
	if err := s.service.RevokeServiceAccountVault(c.Context(), s.getActor(c), c.Params("serviceAccount"), c.Params("vault")); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleSignInServiceAccount(c fiber.Ctx) error {
	var request apitypes.ServiceAccountSignInRequest
	if err := decodeBody(c, &request); err != nil {
		return err
	}
	response, err := s.service.SignInServiceAccount(c.Context(), s.getActor(c), &request)
	if err != nil {
		return err
	}
	if response.ApprovalRequestID != "" {
		return c.Status(fiber.StatusAccepted).JSON(response)
	}
	return c.JSON(response)
}

func (s *Server) handleSignOutServiceAccount(c fiber.Ctx) error {
	if err := s.service.SignOutServiceAccount(c.Context(), getServiceAccountSession(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleListServiceAccountVaults(c fiber.Ctx) error {
	vaults, err := s.service.ListServiceAccountVaults(c.Context(), getServiceAccountSession(c))
	if err != nil {
		return err
	}
	return c.JSON(vaults)
}

func (s *Server) handleListServiceAccountChanges(c fiber.Ctx) error {
	since, limit := int64(0), service.DefaultChangeLimit
	if sinceQuery := c.Query("since"); sinceQuery != "" {
		var err error
		if since, err = strconv.ParseInt(sinceQuery, 10, 64); err != nil {
			since = -1
		}
	}
	if limitQuery := c.Query("limit"); limitQuery != "" {
		var err error
		if limit, err = strconv.Atoi(limitQuery); err != nil {
			limit = 0
		}
	}
	response, err := s.service.ListServiceAccountChanges(c.Context(), getServiceAccountSession(c), c.Params("vault"), since, limit)
	if err != nil {
		return err
	}
	return c.JSON(response)
}
