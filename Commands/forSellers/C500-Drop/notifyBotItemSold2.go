// Inside handleCheckoutWebhook, after firestoreClient.RunTransaction(...) returns err == nil:
if nextItemStatus == "sold" {
	go func(id, chID, msgID string) {
		if syncErr := notifyBotItemSold(context.Background(), botHTTPClient, id, chID, msgID); syncErr != nil {
			log.Printf("⚠️ Discord sold-state sync failed for item %s: %v", id, syncErr)
		} else {
			log.Printf("📣 Notified Discord bot that item %s is sold (msg=%s)", id, msgID)
		}
	}(resolvedItemID, resolvedChannelID, resolvedMessageID)
}
