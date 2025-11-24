package handler

import (
	"auto-reconcile/internal/repository"
	"auto-reconcile/internal/usecase"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	Reconciler   *usecase.Reconciler
	DiscRepo     *repository.DiscrepancyRepo
	RegistryRepo *repository.RegistryRepo
}

func NewRouter(h *Handler) *gin.Engine {
	r := gin.Default()

	r.GET("/healthz", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})

	r.GET("/discrepancies/:file_id/sum", h.GetDiscrepancySum)

	return r
}

// Пример обработчика: сумма расхождений по ID файла
func (h *Handler) GetDiscrepancySum(c *gin.Context) {
	fileIDStr := c.Param("file_id")
	fileID, err := uuid.Parse(fileIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid UUID"})
		return
	}

	sum, err := h.DiscRepo.SumAmount(c.Request.Context(), fileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get sum", "details": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"sum": sum.StringFixed(2)})
}
