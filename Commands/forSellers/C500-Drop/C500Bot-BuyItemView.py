class C500Bot(commands.Bot):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.http_session: aiohttp.ClientSession | None = None

    async def setup_hook(self) -> None:
        self.http_session = aiohttp.ClientSession()
        self.add_dynamic_items(BuyButton)

    async def close(self) -> None:
        if self.http_session and not self.http_session.closed:
            await self.http_session.close()
        await super().close()


class BuyItemView(discord.ui.View):
    def __init__(self, item_id: str, formatted_price: str):
        super().__init__(timeout=None)
        self.add_item(BuyButton(item_id=item_id, label=f"Buy Now ({formatted_price})"))
