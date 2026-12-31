package api

import (
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/tryhisar/hisar/core/apitypes"
)

// maxAttachmentChunkBody holds one sealed 64 KiB chunk, base64-encoded, in its JSON object.
const maxAttachmentChunkBody = 128 << 10

func (s *Server) handleCreateAttachment(c fiber.Ctx) error {
	// A reader is refused before the body is read; CreateAttachment checks again.
	if err := s.service.CheckItemWrite(c.Context(), s.getActor(c), c.Params("vault")); err != nil {
		return err
	}
	var request apitypes.CreateAttachmentRequest
	if err := decodeBody(c, &request); err != nil {
		return err
	}
	attachment, err := s.service.CreateAttachment(c.Context(), s.getActor(c), c.Params("vault"), c.Params("attachment"), &request)
	if err != nil {
		return err
	}
	return c.JSON(attachment)
}

func (s *Server) handleGetAttachment(c fiber.Ctx) error {
	attachment, err := s.service.GetAttachment(c.Context(), s.getActor(c), c.Params("vault"), c.Params("attachment"))
	if err != nil {
		return err
	}
	return c.JSON(attachment)
}

func (s *Server) handleDeleteAttachment(c fiber.Ctx) error {
	if err := s.service.DeleteAttachment(c.Context(), s.getActor(c), c.Params("vault"), c.Params("attachment")); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// parseChunkIndex turns a malformed index into -1, which the service refuses.
func parseChunkIndex(c fiber.Ctx) int64 {
	index, err := strconv.ParseInt(c.Params("n"), 10, 64)
	if err != nil {
		return -1
	}
	return index
}

func (s *Server) handlePutAttachmentChunk(c fiber.Ctx) error {
	if err := s.service.CheckItemWrite(c.Context(), s.getActor(c), c.Params("vault")); err != nil {
		return err
	}
	var chunk apitypes.AttachmentChunk
	if err := decodeBodyWithLimit(c, &chunk, maxAttachmentChunkBody); err != nil {
		return err
	}
	if err := s.service.PutAttachmentChunk(c.Context(), s.getActor(c), c.Params("vault"), c.Params("attachment"), parseChunkIndex(c), &chunk); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) handleGetAttachmentChunk(c fiber.Ctx) error {
	chunk, err := s.service.GetAttachmentChunk(c.Context(), s.getActor(c), c.Params("vault"), c.Params("attachment"), parseChunkIndex(c))
	if err != nil {
		return err
	}
	return c.JSON(chunk)
}
