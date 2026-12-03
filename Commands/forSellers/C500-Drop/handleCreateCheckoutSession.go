// CreateCheckoutRequest matches the payload sent by BuyButton.callback in Python
type CreateCheckoutRequest struct {
	ItemID          string `json:"item_id" binding:"required"`
	BuyerDiscordID  string `json:"buyer_discord_id" binding:"required"`
	BuyerUsername   string `json:"buyer_username"`
	GuildID         string `json:"guild_id"`
	ChannelID       string `json:"channel_id"`
	MessageID       string `json:"message_id"`
}

// CreateCheckoutResponse returns the checkout URL to the Python bot
type CreateCheckoutResponse struct {
	Success     bool   `json:"success"`
	CheckoutURL string `json:"checkout_url"`
	ItemID      string `json:"item_id"`
}

// handleCreateCheckoutSession verifies inventory availability in Firestore and returns a checkout URL
func handleCreateCheckoutSession(c *gin.Context) {
	var req CreateCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Error binding checkout JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid checkout request payload",
		})
		return
	}

	ctx := c.Request.Context()
	itemRef := firestoreClient.Collection("inventory").Doc(req.ItemID)

	var (
		title      string
		priceCents int64
		sessionID  string
	)

	err := firestoreClient.RunTransaction(ctx, func(txCtx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(itemRef)
		if err != nil {
			return err
		}

		data := snap.Data()
		status, _ := data["status"].(string)
		if status != "available" {
			return fmt.Errorf("ITEM_UNAVAILABLE:%s", status)
		}

		title, _ = data["title"].(string)
		switch v := data["price_cents"].(type) {
		case int64:
			priceCents = v
		case int:
			priceCents = int64(v)
		case float64:
			priceCents = int64(v)
		}

		checkoutDoc := firestoreClient.Collection("checkout_sessions").NewDoc()
		sessionID = checkoutDoc.ID

		// Reserve/lock the item while checkout is in progress
		if err := tx.Update(itemRef, []firestore.Update{
			{Path: "status", Value: "reserved"},
			{Path: "reserved_by_discord_id", Value: req.BuyerDiscordID},
			{Path: "active_checkout_id", Value: sessionID},
			{Path: "updated_at", Value: firestore.ServerTimestamp},
		}); err != nil {
			return err
		}

		return tx.Set(checkoutDoc, map[string]interface{}{
			"session_id":        sessionID,
			"item_id":           req.ItemID,
			"title":             title,
			"price_cents":       priceCents,
			"buyer_discord_id":  req.BuyerDiscordID,
			"buyer_username":    req.BuyerUsername,
			"guild_id":          req.GuildID,
			"channel_id":        req.ChannelID,
			"message_id":        req.MessageID,
			"status":            "pending",
			"created_at":        firestore.ServerTimestamp,
		})
	})

	if err != nil {
		if status.Code(err) == codes.NotFound {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"error":   "Inventory item not found",
			})
			return
		}
		if strings.HasPrefix(err.Error(), "ITEM_UNAVAILABLE:") {
			currentStatus := strings.TrimPrefix(err.Error(), "ITEM_UNAVAILABLE:")
			if currentStatus == "" {
				currentStatus = "unavailable"
			}
			c.JSON(http.StatusConflict, gin.H{
				"success": false,
				"error":   fmt.Sprintf("Item is currently %s", currentStatus),
			})
			return
		}

		log.Printf("Firestore checkout transaction failed for item %s: %v", req.ItemID, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"error":   "Failed to reserve inventory item",
		})
		return
	}

	// Build or fetch your provider checkout link (Stripe / Gumroad / storefront session)
	// using sessionID, req.ItemID, and priceCents.
	checkoutBaseURL := strings.TrimRight(os.Getenv("CHECKOUT_BASE_URL"), "/")
	if checkoutBaseURL == "" {
		checkoutBaseURL = "https://shop.golfdate.email/checkout"
	}
	checkoutURL := fmt.Sprintf("%s?session=%s&item=%s", checkoutBaseURL, sessionID, req.ItemID)

	log.Printf("🛒 Checkout session %s created for item %s (%s) by %s", sessionID, req.ItemID, title, req.BuyerDiscordID)

	c.JSON(http.StatusOK, CreateCheckoutResponse{
		Success:     true,
		CheckoutURL: checkoutURL,
		ItemID:      req.ItemID,
	})
}
