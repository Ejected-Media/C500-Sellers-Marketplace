// === Internal API Group ===
internal := r.Group("/api/internal")
{
	internal.POST("/create-checkout", handleCreateCheckoutSession)
	internal.POST("/go-live-trigger", handleGoLiveTrigger)
	// NEW ROUTE HERE:
	internal.POST("/create-item", handleCreateItem)
}
