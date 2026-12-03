// CheckoutWebhookRequest handles payment completion, cancellation, or expiration webhooks
type CheckoutWebhookRequest struct {
	SessionID   string `json:"session_id"`
	ItemID      string `json:"item_id"`
	Event       string `json:"event" binding:"required"` // e.g., "order.paid", "checkout.completed", "checkout.expired", "checkout.cancelled"
	ExternalRef string `json:"external_ref"`              // Optional Stripe session ID or Gumroad sale ID
}

// ReleaseReservationRequest manually or automatically releases a reserved item back to available
type ReleaseReservationRequest struct {
	SessionID string `json:"session_id"`
	ItemID    string `json:"item_id" binding:"required"`
	Reason    string `json:"reason"` // e.g., "timeout", "cancelled", "admin_release"
}

// handleCheckoutWebhook transitions inventory status from "reserved" -> "sold" or back to "available"
func handleCheckoutWebhook(c *gin.Context) {
	var req CheckoutWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Error binding webhook JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Invalid webhook payload",
		})
		return
	}

	ctx := c.Request.Context()
	event := strings.ToLower(strings.TrimSpace(req.Event))

	var (
		nextItemStatus    string
		nextSessionStatus string
	)

	switch event {
	case "order.paid", "checkout.completed", "payment.succeeded", "sale":
		nextItemStatus = "sold"
		nextSessionStatus = "completed"
	case "checkout.expired", "checkout.cancelled", "payment.failed", "refunded":
		nextItemStatus = "available"
		nextSessionStatus = strings.TrimPrefix(event, "checkout.")
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   fmt.Sprintf("Unsupported webhook event: %s", req.Event),
		})
		return
	}

	var resolvedItemID string

	err := firestoreClient.RunTransaction(ctx, func(txCtx context.Context, tx *firestore.Transaction) error {
		itemID := strings.TrimSpace(req.ItemID)

		var sessionRef *firestore.DocumentRef
		if strings.TrimSpace(req.SessionID) != "" {
			sessionRef = firestoreClient.Collection("checkout_sessions").Doc(strings.TrimSpace(req.SessionID))
			sessionSnap, err := tx.Get(sessionRef)
			if err != nil {
				return err
			}
			if itemID == "" {
				itemID, _ = sessionSnap.Data()["item_id"].(string)
			}
		}

		if itemID == "" {
			return fmt.Errorf("MISSING_ITEM_ID")
		}
		resolvedItemID = itemID

		itemRef := firestoreClient.Collection("inventory").Doc(itemID)
		itemSnap, err := tx.Get(itemRef)
		if err != nil {
			return err
		}

		itemData := itemSnap.Data()
		currentStatus, _ := itemData["status"].(string)
		activeSessionID, _ := itemData["active_checkout_id"].(string)

		// If a newer reservation took over this item, do not clobber it on an old expiry/cancel webhook
		if nextItemStatus == "available" && activeSessionID != "" && req.SessionID != "" && activeSessionID != req.SessionID {
			return fmt.Errorf("STALE_SESSION:%s", activeSessionID)
		}

		// Prevent re-opening an already sold item unless explicitly refunded
		if currentStatus == "sold" && event != "refunded" {
			return fmt.Errorf("ALREADY_SOLD")
		}

		itemUpdates := []firestore.Update{
			{Path: "status", Value: nextItemStatus},
			{Path: "updated_at", Value: firestore.ServerTimestamp},
		}

		if nextItemStatus == "sold" {
			itemUpdates = append(itemUpdates,
				firestore.Update{Path: "sold_at", Value: firestore.ServerTimestamp},
				firestore.Update{Path: "sold_checkout_id", Value: req.SessionID},
			)
		} else {
			itemUpdates = append(itemUpdates,
				firestore.Update{Path: "reserved_by_discord_id", Value: ""},
				firestore.Update{Path: "active_checkout_id", Value: ""},
			)
		}

		if err := tx.Update(itemRef, itemUpdates); err != nil {
			return err
		}

		if sessionRef != nil {
			sessionUpdates := []firestore.Update{
				{Path: "status", Value: nextSessionStatus},
				{Path: "webhook_event", Value: req.Event},
				{Path: "updated_at", Value: firestore.ServerTimestamp},
			}
			if req.ExternalRef != "" {
				sessionUpdates = append(sessionUpdates, firestore.Update{
					Path:  "external_ref",
					Value: req.ExternalRef,
				})
			}
			if err := tx.Update(sessionRef, sessionUpdates); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		switch {
		case status.Code(err) == codes.NotFound:
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Inventory item or checkout session not found"})
		case err.Error() == "MISSING_ITEM_ID":
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "item_id or session_id is required"})
		case err.Error() == "ALREADY_SOLD":
			c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Item is already marked sold"})
		case strings.HasPrefix(err.Error(), "STALE_SESSION:"):
			c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Ignored stale session update; item has a newer active reservation"})
		default:
			log.Printf("Webhook transaction failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to update inventory status"})
		}
		return
	}

	log.Printf("🔄 Inventory %s -> %s (event=%s, session=%s)", resolvedItemID, nextItemStatus, req.Event, req.SessionID)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"item_id": resolvedItemID,
		"status":  nextItemStatus,
	})
}

// handleReleaseReservation moves a "reserved" item back to "available"
func handleReleaseReservation(c *gin.Context) {
	var req ReleaseReservationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Error binding release reservation JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "item_id is required",
		})
		return
	}

	ctx := c.Request.Context()
	itemRef := firestoreClient.Collection("inventory").Doc(strings.TrimSpace(req.ItemID))

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "released"
	}

	err := firestoreClient.RunTransaction(ctx, func(txCtx context.Context, tx *firestore.Transaction) error {
		itemSnap, err := tx.Get(itemRef)
		if err != nil {
			return err
		}

		data := itemSnap.Data()
		currentStatus, _ := data["status"].(string)
		activeSessionID, _ := data["active_checkout_id"].(string)

		if currentStatus == "sold" {
			return fmt.Errorf("ITEM_SOLD")
		}

		// If a session_id was supplied and doesn't match the active lock, do not release someone else's hold
		if req.SessionID != "" && activeSessionID != "" && activeSessionID != req.SessionID {
			return fmt.Errorf("SESSION_MISMATCH")
		}

		if err := tx.Update(itemRef, []firestore.Update{
			{Path: "status", Value: "available"},
			{Path: "reserved_by_discord_id", Value: ""},
			{Path: "active_checkout_id", Value: ""},
			{Path: "last_release_reason", Value: reason},
			{Path: "updated_at", Value: firestore.ServerTimestamp},
		}); err != nil {
			return err
		}

		sessionToClose := req.SessionID
		if sessionToClose == "" {
			sessionToClose = activeSessionID
		}

		if sessionToClose != "" {
			sessionRef := firestoreClient.Collection("checkout_sessions").Doc(sessionToClose)
			if _, err := tx.Get(sessionRef); err == nil {
				if err := tx.Update(sessionRef, []firestore.Update{
					{Path: "status", Value: "released"},
					{Path: "release_reason", Value: reason},
					{Path: "updated_at", Value: firestore.ServerTimestamp},
				}); err != nil {
					return err
				}
			}
		}

		return nil
	})

	if err != nil {
		switch {
		case status.Code(err) == codes.NotFound:
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Inventory item not found"})
		case err.Error() == "ITEM_SOLD":
			c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Cannot release a sold item"})
		case err.Error() == "SESSION_MISMATCH":
			c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Reservation belongs to a different checkout session"})
		default:
			log.Printf("Release reservation transaction failed for %s: %v", req.ItemID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to release reservation"})
		}
		return
	}

	log.Printf("🔓 Released reservation on item %s (reason=%s)", req.ItemID, reason)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"item_id": req.ItemID,
		"status":  "available",
	})
}
