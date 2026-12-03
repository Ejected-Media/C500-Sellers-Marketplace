// SoldNotificationPayload matches the JSON expected by the Python bot's /api/internal/notify-item-sold route
type SoldNotificationPayload struct {
	ItemID    string `json:"item_id"`
	ChannelID string `json:"channel_id"`
	MessageID string `json:"message_id"`
}

// notifyBotItemSold sends a best-effort POST notification to the Discord bot so it can disable the Buy button
func notifyBotItemSold(ctx context.Context, httpClient *http.Client, itemID, channelID, messageID string) error {
	if strings.TrimSpace(itemID) == "" || strings.TrimSpace(channelID) == "" || strings.TrimSpace(messageID) == "" {
		return fmt.Errorf("missing item_id, channel_id, or message_id for Discord sync")
	}

	botSyncURL := strings.TrimRight(os.Getenv("BOT_SYNC_URL"), "/")
	if botSyncURL == "" {
		botSyncURL = "http://localhost:8081"
	}
	endpoint := fmt.Sprintf("%s/api/internal/notify-item-sold", botSyncURL)

	payload := SoldNotificationPayload{
		ItemID:    itemID,
		ChannelID: channelID,
		MessageID: messageID,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal sold notification payload: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build sold notification request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	if token := strings.TrimSpace(os.Getenv("INTERNAL_BOT_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("post to %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bot sold sync returned HTTP %d", resp.StatusCode)
	}

	return nil
}
