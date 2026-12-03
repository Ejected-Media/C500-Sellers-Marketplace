// handleCreateItem processes the submission of the "Create Drop" modal
func handleCreateItem(c *gin.Context) {
	var req CreateItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Error binding JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid form data"})
		return
	}

	ctx := context.Background()
	log.Printf("📦 Creating new item for Builder %s: %s", req.BuilderDiscordID, req.Title)

	// --- STEP 1: Price Conversion (String -> Cents) ---
	priceCents, err := convertPriceStringToCents(req.PriceString)
	if err != nil {
		log.Printf("Price conversion error for '%s': %v", req.PriceString, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid price format. Use format like '450.00'"})
		return
	}

	// --- STEP 2: Save to Firestore ---
	// We use .Add() to let Firestore generate a unique ID for us.
	// Note: In a real app, you should verify the builderId exists in the 'builders' collection first.
	docRef, _, err := firestoreClient.Collection("inventory").Add(ctx, map[string]interface{}{
		"builder_id":  req.BuilderDiscordID,
		"title":       req.Title,
		"description": req.Description,
		"image_url":   req.ImageURL,
		"price_cents": priceCents,
		"status":      "available", // Default status
		"guild_tag":   req.GuildTag, // Default to "builder" if empty in prod logic
		"created_at":  firestore.ServerTimestamp,
	})

	if err != nil {
		log.Printf("Failed to save item to Firestore: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error saving item"})
		return
	}

	realItemID := docRef.ID
	log.Printf("✅ Item created successfully. ID: %s", realItemID)

	// --- STEP 3: Respond to Python ---
	// Return the real ID so Python can attach it to the "Buy Now" button
	c.JSON(http.StatusOK, CreateItemResponse{
		Success:        true,
		ItemID:         realItemID,
		// Send back a clean formatted string for the embed display
		FormattedPrice: fmt.Sprintf("$%.2f", float64(priceCents)/100.0),
	})
}
