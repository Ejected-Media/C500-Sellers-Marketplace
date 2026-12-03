// CreateItemRequest is the data submitted by the builder in the Discord Modal
type CreateItemRequest struct {
	BuilderDiscordID string `json:"builder_discord_id" binding:"required"`
	Title            string `json:"title" binding:"required"`
	Description      string `json:"description" binding:"required"`
	ImageURL         string `json:"image_url" binding:"required"`
	// We accept price as a string (e.g., "450.00") to handle user input safely
	PriceString      string `json:"price_string" binding:"required"`
	GuildTag         string `json:"guild_tag"` // e.g., "builder", "artisan"
}

// CreateItemResponse is what we send back to Python so it can build the Embed
type CreateItemResponse struct {
	ItemID         string `json:"item_id"`         // The REAL Firestore ID
	FormattedPrice string `json:"formatted_price"` // e.g., "$450.00"
	Success        bool   `json:"success"`
}
