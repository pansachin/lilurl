package lilurl

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jmoiron/sqlx"
	model "github.com/pansachin/lilurl/app/models/lilurl"
	store "github.com/pansachin/lilurl/app/models/lilurl/db"
)

type Handler struct {
	db     *model.Core
	logger *slog.Logger
}

// NewHandler initializes a new handler
func NewHandler(db *sqlx.DB, logger *slog.Logger) *Handler {
	return &Handler{
		db:     model.New(db, logger),
		logger: logger,
	}
}

func (h *Handler) logError(c fiber.Ctx, message string, cause any) {
	// Use the route pattern so short links and query strings stay out of logs.
	h.logger.Error(message, "error", cause, "method", c.Method(), "path", c.Route().Path)
}

func (h *Handler) serverError(c fiber.Ctx, message string, err error) error {
	h.logError(c, message, err)
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
		"error": err.Error(),
	})
}

func (h *Handler) Create(c fiber.Ctx) error {
	var payload model.CreateLilURL

	if err := c.Bind().Body(&payload); err != nil {
		// Decoder messages may quote values from the request body.
		h.logError(c, "failed to bind request body", fmt.Sprintf("%T", err))
		return c.SendStatus(fiber.StatusBadRequest)
	}

	now := time.Now().Truncate(time.Second)
	payload.CreatedAt = now
	payload.UpdatedAt = now
	res, err := h.db.Create(payload)
	if err != nil {
		return h.serverError(c, "failed to create short URL", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"result": res,
	})
}

// GetByID retrieves a lilurl by its ID
func (h *Handler) GetByID(c fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "id is required",
		})
	}

	intId, err := strconv.Atoi(id)
	if err != nil {
		h.logError(c, "failed to parse URL ID", errors.Unwrap(err))
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "id must be a number",
		})
	}

	res, err := h.db.GetByID(int64(intId))
	if err != nil {
		return h.serverError(c, "failed to look up URL by ID", err)
	}

	if res.ID == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "not found",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"result": res,
	})
}

// GetByShortURL retrieves a lilurl by its short URL
func (h *Handler) GetByShortURL(c fiber.Ctx) error {
	lilurl := c.Params("lilurl")
	if lilurl == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "hash is required",
		})
	}

	res, err := h.db.GetByShortURL(lilurl)
	if err != nil {
		return h.serverError(c, "failed to look up short URL", err)
	}

	if res.ID == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "not found",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"result": res,
	})
}

// Delete soft-deletes a lilurl by its ID
func (h *Handler) Delete(c fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "id is required",
		})
	}

	intId, err := strconv.Atoi(id)
	if err != nil {
		h.logError(c, "failed to parse URL ID", errors.Unwrap(err))
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "id must be a number",
		})
	}

	if err := h.db.Delete(int64(intId)); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "not found",
			})
		}
		return h.serverError(c, "failed to delete short URL", err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// Get return the original URL by lilurl
func (h *Handler) Get(c fiber.Ctx) error {
	lilurl := c.Params("lilurl")
	if lilurl == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "hash is required",
		})
	}

	res, err := h.db.GetByShortURL(lilurl)
	if err != nil {
		return h.serverError(c, "failed to resolve redirect", err)
	}

	if res.ID == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "not found",
		})
	}

	c.Response().Header.Add("Location", res.Long)
	return c.Status(fiber.StatusTemporaryRedirect).Send(nil)
}
